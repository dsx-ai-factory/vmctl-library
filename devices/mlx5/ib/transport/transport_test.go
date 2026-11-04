// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package transport

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"testing"
	"time"
)

type testMemory struct {
	data      []byte
	pd, key   uint32
	access    [4]bool
	writes    int
	failWrite error
}

func (m *testMemory) Validate(pd, key uint32, address uint64, length uint32, access Access) error {
	if pd != m.pd || key != m.key || access > RemoteWrite || !m.access[access] || address > uint64(len(m.data)) || uint64(length) > uint64(len(m.data))-address {
		return fmt.Errorf("denied pd=%d key=%d address=%d length=%d access=%d", pd, key, address, length, access)
	}
	return nil
}

func (m *testMemory) Read(pd, key uint32, address uint64, dst []byte, remote bool) error {
	a := LocalRead
	if remote {
		a = RemoteRead
	}
	if err := m.Validate(pd, key, address, uint32(len(dst)), a); err != nil {
		return err
	}
	copy(dst, m.data[address:address+uint64(len(dst))])
	return nil
}

func (m *testMemory) Write(pd, key uint32, address uint64, src []byte, remote bool) error {
	a := LocalWrite
	if remote {
		a = RemoteWrite
	}
	if err := m.Validate(pd, key, address, uint32(len(src)), a); err != nil {
		return err
	}
	if m.failWrite != nil {
		return m.failWrite
	}
	copy(m.data[address:address+uint64(len(src))], src)
	m.writes++
	return nil
}

func pair(t *testing.T, kind QPType) (*Engine, *Engine, *testMemory, *testMemory) {
	t.Helper()
	ma := &testMemory{data: make([]byte, 1<<16), pd: 7, key: 11, access: [4]bool{true, true, true, true}}
	mb := &testMemory{data: make([]byte, 1<<16), pd: 8, key: 12, access: [4]bool{true, true, true, true}}
	a, err := New(Config{LID: 1}, ma)
	if err != nil {
		t.Fatal(err)
	}
	b, err := New(Config{LID: 2}, mb)
	if err != nil {
		t.Fatal(err)
	}
	for i, e := range []*Engine{a, b} {
		c := QPConfig{QPN: uint32(i + 3), Type: kind, PD: uint32(i + 7), PKey: 0xffff, QKey: 0x1234, DestinationQPN: uint32(4 - i), DestinationLID: uint16(2 - i), MTU: 256, Retry: 3, RNRRetry: 3, Timeout: time.Millisecond, RemoteRead: true, RemoteWrite: true, RNRTimeout: 1}
		if err := e.CreateQP(c); err != nil {
			t.Fatal(err)
		}
		for _, state := range []State{Init, RTR, RTS} {
			c.State = state
			if err := e.ModifyQP(c); err != nil {
				t.Fatal(err)
			}
		}
	}
	return a, b, ma, mb
}

func packet(t *testing.T, e *Engine) Packet {
	t.Helper()
	p, ok := e.NextPacket()
	if !ok {
		t.Fatal("missing packet")
	}
	wire, err := Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	p, err = Parse(wire)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func pump(t *testing.T, a, b *Engine) {
	t.Helper()
	for n := 0; n < 10000; n++ {
		if err := a.Tick(a.now); err != nil {
			t.Fatal(err)
		}
		if err := b.Tick(b.now); err != nil {
			t.Fatal(err)
		}
		moved := false
		for _, direction := range [][2]*Engine{{a, b}, {b, a}} {
			p, ok := direction[0].NextPacket()
			if !ok {
				continue
			}
			wire, err := Marshal(p)
			if err != nil {
				t.Fatal(err)
			}
			p, err = Parse(wire)
			if err != nil {
				t.Fatal(err)
			}
			if err := direction[1].Receive(p); err != nil {
				t.Fatal(err)
			}
			moved = true
		}
		if !moved {
			return
		}
	}
	t.Fatal("packet pump did not quiesce")
}

func completion(t *testing.T, e *Engine, receive bool, status Status) Completion {
	t.Helper()
	c, ok := e.NextCompletion()
	if !ok || c.Receive != receive || c.Status != status {
		t.Fatalf("completion %+v present=%v; want receive=%v status=%d", c, ok, receive, status)
	}
	return c
}

func TestSendAcrossMTUAndSGEs(t *testing.T) {
	a, b, ma, mb := pair(t, RC)
	for i := range ma.data[:5201] {
		ma.data[i] = byte(i * 17)
	}
	if err := b.PostReceive(4, ReceiveRequest{WorkID: 99, SGEs: []SGE{{Address: 3, Length: 17, Key: 12}, {Address: 4093, Length: 5184, Key: 12}}}); err != nil {
		t.Fatal(err)
	}
	if err := a.PostSend(3, SendRequest{WorkID: 77, Operation: Send, SGEs: []SGE{{Address: 0, Length: 5201, Key: 11}}, Signaled: true, Solicited: true}); err != nil {
		t.Fatal(err)
	}
	pump(t, a, b)
	c := completion(t, a, false, Success)
	if c.WorkID != 77 || c.Length != 5201 {
		t.Fatalf("send completion %+v", c)
	}
	c = completion(t, b, true, Success)
	if c.WorkID != 99 || c.Length != 5201 || !c.Solicited {
		t.Fatalf("receive completion %+v", c)
	}
	got := append(append([]byte{}, mb.data[3:20]...), mb.data[4093:9277]...)
	if !bytes.Equal(got, ma.data[:5201]) {
		t.Fatal("SEND payload differs")
	}
}

func TestReadWriteIntegrityAndPermissions(t *testing.T) {
	for _, op := range []Operation{Write, Read} {
		t.Run(fmt.Sprint(op), func(t *testing.T) {
			a, b, ma, mb := pair(t, RC)
			payload := make([]byte, 4099)
			for i := range payload {
				payload[i] = byte(i*13 + 5)
			}
			if op == Write {
				copy(ma.data[11:], payload)
			} else {
				copy(mb.data[4093:], payload)
			}
			if err := a.PostSend(3, SendRequest{WorkID: 123, Operation: op, SGEs: []SGE{{Address: 11, Length: 4099, Key: 11}}, RemoteAddress: 4093, RemoteKey: 12, Signaled: true}); err != nil {
				t.Fatal(err)
			}
			pump(t, a, b)
			completion(t, a, false, Success)
			got := mb.data[4093:8192]
			if op == Read {
				got = ma.data[11:4110]
			}
			if !bytes.Equal(got, payload) {
				t.Fatal("RDMA payload differs")
			}
			if _, ok := b.NextCompletion(); ok {
				t.Fatal("plain RDMA must not consume a receive WQE")
			}
		})
	}
	for _, field := range []string{"rkey", "pd", "mr_permission", "qp_permission", "range"} {
		t.Run(field, func(t *testing.T) {
			a, b, ma, mb := pair(t, RC)
			copy(ma.data, []byte("secret"))
			r := SendRequest{Operation: Write, SGEs: []SGE{{Length: 6, Key: 11}}, RemoteKey: 12, Signaled: true}
			switch field {
			case "rkey":
				r.RemoteKey++
			case "pd":
				mb.pd++
			case "mr_permission":
				mb.access[RemoteWrite] = false
			case "qp_permission":
				b.qps[4].config.RemoteWrite = false
			case "range":
				r.RemoteAddress = uint64(len(mb.data) - 3)
			}
			if err := a.PostSend(3, r); err != nil {
				t.Fatal(err)
			}
			if err := b.Receive(packet(t, a)); err == nil {
				t.Fatal("remote violation accepted")
			}
			if mb.writes != 0 {
				t.Fatal("unauthorized memory changed")
			}
			if err := a.Receive(packet(t, b)); err != nil {
				t.Fatal(err)
			}
			completion(t, a, false, RemoteAccessError)
		})
	}
}

func TestAckLossDuplicateAndPSNWrap(t *testing.T) {
	a, b, ma, mb := pair(t, RC)
	a.qps[3].sendPSN = PSNMask
	b.qps[4].receivePSN = PSNMask
	copy(ma.data, []byte("unique"))
	if err := b.PostReceive(4, ReceiveRequest{SGEs: []SGE{{Length: 6, Key: 12}}}); err != nil {
		t.Fatal(err)
	}
	if err := a.PostSend(3, SendRequest{Operation: Send, SGEs: []SGE{{Length: 6, Key: 11}}, Signaled: true}); err != nil {
		t.Fatal(err)
	}
	p := packet(t, a)
	if err := b.Receive(p); err != nil {
		t.Fatal(err)
	}
	packet(t, b) // Lose the first ACK.
	if err := a.Tick(a.now.Add(time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	retry := packet(t, a)
	if retry.PSN != p.PSN {
		t.Fatal("retry changed PSN")
	}
	if err := b.Receive(retry); err != nil {
		t.Fatal(err)
	}
	if err := a.Receive(packet(t, b)); err != nil {
		t.Fatal(err)
	}
	completion(t, a, false, Success)
	completion(t, b, true, Success)
	if _, ok := b.NextCompletion(); ok || mb.writes != 1 {
		t.Fatal("duplicate packet delivered twice")
	}
	if a.qps[3].sendPSN != 0 || b.qps[4].receivePSN != 0 {
		t.Fatal("24-bit PSN did not wrap")
	}
}

func TestReadResponseLossReplaysSavedSnapshot(t *testing.T) {
	a, b, ma, mb := pair(t, RC)
	for i := range mb.data[:777] {
		mb.data[i] = byte(i)
	}
	want := bytes.Clone(mb.data[:777])
	if err := a.PostSend(3, SendRequest{Operation: Read, SGEs: []SGE{{Length: 777, Key: 11}}, RemoteKey: 12, Signaled: true}); err != nil {
		t.Fatal(err)
	}
	if err := b.Receive(packet(t, a)); err != nil {
		t.Fatal(err)
	}
	if err := a.Receive(packet(t, b)); err != nil {
		t.Fatal(err)
	}
	if err := b.Tick(b.now); err != nil {
		t.Fatal(err)
	}
	packet(t, b)  // Drop a middle response.
	pump(t, a, b) // Later responses cannot skip the hole.
	clear(mb.data[:777])
	if err := a.Tick(a.now.Add(time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	pump(t, a, b)
	completion(t, a, false, Success)
	if !bytes.Equal(ma.data[:777], want) {
		t.Fatal("READ retry did not preserve saved response data")
	}
}

func TestRNRRecoveryAndExhaustion(t *testing.T) {
	for _, timeout := range []time.Duration{0, time.Millisecond} {
		for _, recover := range []bool{true, false} {
			t.Run(fmt.Sprintf("timeout=%v/recover=%v", timeout, recover), func(t *testing.T) {
				a, b, ma, mb := pair(t, RC)
				config, err := a.QP(3)
				if err != nil {
					t.Fatal(err)
				}
				config.Timeout = timeout
				if err := a.ModifyQP(config); err != nil {
					t.Fatal(err)
				}
				copy(ma.data, []byte("hello"))
				a.qps[3].config.RNRRetry = 1
				if err := a.PostSend(3, SendRequest{Operation: Send, SGEs: []SGE{{Length: 5, Key: 11}}, Signaled: true}); err != nil {
					t.Fatal(err)
				}
				pump(t, a, b)
				if _, ok := a.NextCompletion(); ok {
					t.Fatal("RNR completed too early")
				}
				if recover {
					if err := b.PostReceive(4, ReceiveRequest{SGEs: []SGE{{Length: 5, Key: 12}}}); err != nil {
						t.Fatal(err)
					}
				}
				if err := a.Tick(a.now.Add(time.Millisecond)); err != nil {
					t.Fatal(err)
				}
				pump(t, a, b)
				if recover {
					completion(t, a, false, Success)
					completion(t, b, true, Success)
					if string(mb.data[:5]) != "hello" {
						t.Fatal("RNR recovery payload differs")
					}
				} else {
					completion(t, a, false, RNRRetryExceeded)
				}
			})
		}
	}
}

func TestUDDatagramsAndProtection(t *testing.T) {
	a, b, ma, mb := pair(t, UD)
	copy(ma.data, []byte("datagram"))
	r := SendRequest{Operation: Send, SGEs: []SGE{{Length: 8, Key: 11}}, DestinationLID: 2, DestinationQPN: 4, QKey: 0x1234, Signaled: true}
	if err := a.PostSend(3, r); err != nil {
		t.Fatal(err)
	}
	pump(t, a, b) // No receive: silent UD loss, sender may still complete.
	completion(t, a, false, Success)
	if _, ok := b.NextCompletion(); ok || mb.writes != 0 {
		t.Fatal("UD missing receive was delivered")
	}
	if err := b.PostReceive(4, ReceiveRequest{WorkID: 8, SGEs: []SGE{{Address: 33, Length: 8, Key: 12}}}); err != nil {
		t.Fatal(err)
	}
	if err := a.PostSend(3, r); err != nil {
		t.Fatal(err)
	}
	p := packet(t, a)
	p.QKey++
	if err := b.Receive(p); err == nil {
		t.Fatal("wrong UD Q_Key accepted")
	}
	p.QKey--
	p.PKey = 0x7fff
	b.qps[4].config.PKey = 0x7fff
	if err := b.Receive(p); err == nil {
		t.Fatal("two limited partition members communicated")
	}
	b.qps[4].config.PKey = 0xffff
	if err := b.Receive(p); err != nil {
		t.Fatal(err)
	}
	c := completion(t, b, true, Success)
	if c.SourceQPN != 3 || c.SourceLID != 1 || c.Length != 8 || string(mb.data[33:41]) != "datagram" {
		t.Fatalf("UD receive %+v", c)
	}
	r.SGEs[0].Length = 257
	if err := a.PostSend(3, r); err == nil {
		t.Fatal("UD message was segmented")
	}
}

func TestDisconnectResetAndInvalidRequests(t *testing.T) {
	a, b, _, _ := pair(t, RC)
	if err := a.PostSend(3, SendRequest{WorkID: 7, Operation: Send, Inline: []byte{1}, Signaled: false}); err != nil {
		t.Fatal(err)
	}
	if err := a.Disconnect(); err != nil {
		t.Fatal(err)
	}
	completion(t, a, false, RetryExceeded) // Errors complete unsignaled work too.
	if _, ok := a.NextPacket(); ok {
		t.Fatal("disconnect retained stale outgoing packet")
	}
	if err := a.PostSend(3, SendRequest{}); err == nil {
		t.Fatal("error QP accepted new work")
	}
	a.Reset()
	if len(a.qps) != 0 || a.buffered != 0 {
		t.Fatal("reset retained transport state")
	}
	c := b.qps[4].config
	c.State = Init
	if err := b.ModifyQP(c); err == nil {
		t.Fatal("RTS to INIT transition accepted")
	}
	if err := b.PostSend(4, SendRequest{Operation: Read, SGEs: []SGE{{Address: math.MaxUint64, Length: 1, Key: 12}}}); err == nil {
		t.Fatal("overflowing local range accepted")
	}
	if err := b.PostSend(4, SendRequest{Operation: Write, Inline: []byte{1}, RemoteAddress: math.MaxUint64, RemoteKey: 11}); err == nil {
		t.Fatal("overflowing remote range accepted")
	}
}

func TestLocalDMACauseAndLengthPreserved(t *testing.T) {
	for _, short := range []bool{false, true} {
		t.Run(fmt.Sprint(short), func(t *testing.T) {
			a, b, _, mb := pair(t, RC)
			sentinel := errors.New("injected DMA failure")
			length := uint32(4)
			if short {
				length = 1
			} else {
				mb.failWrite = sentinel
			}
			if err := b.PostReceive(4, ReceiveRequest{SGEs: []SGE{{Length: length, Key: 12}}}); err != nil {
				t.Fatal(err)
			}
			if err := a.PostSend(3, SendRequest{Operation: Send, Inline: []byte{1, 2, 3, 4}, Signaled: true}); err != nil {
				t.Fatal(err)
			}
			err := b.Receive(packet(t, a))
			if err == nil {
				t.Fatal("DMA failure was hidden")
			}
			status := LocalProtectionError
			remoteStatus := RemoteOperationError
			if short {
				status = LocalLengthError
				remoteStatus = RemoteInvalidRequest
				sentinel = ErrLocalLength
			}
			if !errors.Is(err, sentinel) {
				t.Fatalf("lost cause: %v", err)
			}
			c := completion(t, b, true, status)
			if !errors.Is(c.Err, sentinel) {
				t.Fatal("completion lost cause")
			}
			if err := a.Receive(packet(t, b)); err != nil {
				t.Fatal(err)
			}
			completion(t, a, false, remoteStatus)
		})
	}
}

func TestWireRejectsMalformedAndRoundTrips(t *testing.T) {
	p := Packet{Opcode: OpWriteOnly, SourceLID: 7, DestinationLID: 11, DestinationQPN: 0xabcde, PSN: 0xfedcba, PKey: 0xffff, RemoteAddress: 0x100000003, RemoteKey: 0xdeadbeef, Length: 3, AckRequest: true, Payload: []byte{1, 2, 3}}
	b, err := Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Parse(b)
	if err != nil || got.RemoteAddress != p.RemoteAddress || got.RemoteKey != p.RemoteKey || got.PSN != p.PSN || !got.AckRequest || !bytes.Equal(got.Payload, p.Payload) {
		t.Fatalf("round trip: %+v %v", got, err)
	}
	for _, index := range []int{0, 1, 4, 9, 12, 16, len(b) - 1} {
		bad := bytes.Clone(b)
		bad[index] ^= 1
		if _, err := Parse(bad); err == nil {
			t.Fatalf("accepted malformed byte %d", index)
		}
	}
	for n := 0; n < len(b); n++ {
		if _, err := Parse(b[:n]); err == nil {
			t.Fatalf("accepted truncation to %d", n)
		}
	}
}

func TestQueueBackpressureAndCompletionOverflow(t *testing.T) {
	a, b, _, _ := pair(t, RC)
	a.config.QueueDepth = 1
	if err := a.PostSend(3, SendRequest{Operation: Send, Inline: []byte{1}, Signaled: true}); err != nil {
		t.Fatal(err)
	}
	if err := a.PostSend(3, SendRequest{Operation: Send, Inline: []byte{2}, Signaled: true}); !errors.Is(err, ErrCapacity) {
		t.Fatalf("queue full: %v", err)
	}
	if len(a.qps[3].sends) != 1 || a.buffered != 1 {
		t.Fatal("full queue accepted work")
	}
	if err := b.PostReceive(4, ReceiveRequest{SGEs: []SGE{{Length: 1, Key: 12}}}); err != nil {
		t.Fatal(err)
	}
	pump(t, a, b)
	completion(t, a, false, Success)
	completion(t, b, true, Success)
	if a.buffered != 0 {
		t.Fatal("completed send retained its byte budget")
	}
	if err := a.PostSend(3, SendRequest{Operation: Send, Inline: []byte{2}, Signaled: true}); err != nil {
		t.Fatal(err)
	}
	if err := a.Disconnect(); err != nil {
		t.Fatal(err)
	}
	if a.buffered != 0 {
		t.Fatal("disconnect leaked buffered bytes")
	}
	a.Reset()
	if a.Pending() {
		t.Fatal("reset left pending work")
	}

	a, b, _, _ = pair(t, UD)
	a.config.CompletionQueue = 1
	r := SendRequest{Operation: Send, Inline: []byte{1}, DestinationLID: 2, DestinationQPN: 4, QKey: 0x1234, Signaled: true}
	if err := a.PostSend(3, r); err != nil {
		t.Fatal(err)
	}
	if err := a.PostSend(3, r); err == nil {
		t.Fatal("completion overflow was hidden")
	}
	if err := a.Tick(a.now); err == nil {
		t.Fatal("transport continued after completion loss")
	}
	if err := a.PostSend(3, r); err == nil {
		t.Fatal("transport accepted work after completion loss")
	}
	a.Reset()
	if a.fault != nil {
		t.Fatal("reset did not clear overflow")
	}
}

func TestRetryExhaustionFlushesQueuedUnsignaledWork(t *testing.T) {
	a, _, _, _ := pair(t, RC)
	a.qps[3].config.Retry = 1
	for _, id := range []uint64{5, 6} {
		if err := a.PostSend(3, SendRequest{WorkID: id, Operation: Send, Inline: []byte{1}}); err != nil {
			t.Fatal(err)
		}
	}
	packet(t, a)
	if err := a.Tick(a.now.Add(time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	packet(t, a)
	if err := a.Tick(a.now.Add(time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	if c := completion(t, a, false, RetryExceeded); c.WorkID != 5 {
		t.Fatal(c)
	}
	if c := completion(t, a, false, Flushed); c.WorkID != 6 {
		t.Fatal(c)
	}
	if a.buffered != 0 || a.Pending() {
		t.Fatal("retry exhaustion leaked work")
	}
}

func TestOutOfOrderPacketDoesNotWriteMemory(t *testing.T) {
	a, b, _, mb := pair(t, RC)
	if err := b.PostReceive(4, ReceiveRequest{SGEs: []SGE{{Length: 1, Key: 12}}}); err != nil {
		t.Fatal(err)
	}
	if err := a.PostSend(3, SendRequest{Operation: Send, Inline: []byte{9}, Signaled: true}); err != nil {
		t.Fatal(err)
	}
	p := packet(t, a)
	p.PSN++
	if err := b.Receive(p); err != nil {
		t.Fatal(err)
	}
	if mb.writes != 0 {
		t.Fatal("out-of-order packet changed guest memory")
	}
	ack := packet(t, b)
	if ack.Syndrome != AckSequence || ack.PSN != 0 {
		t.Fatal("missing sequence NAK")
	}
	p.PSN--
	if err := b.Receive(p); err != nil {
		t.Fatal(err)
	}
	if err := a.Receive(packet(t, b)); err != nil {
		t.Fatal(err)
	}
	completion(t, a, false, Success)
	completion(t, b, true, Success)
}

func TestPacketOwnershipAndZeroLengthSend(t *testing.T) {
	a, b, _, mb := pair(t, RC)
	if err := b.PostReceive(4, ReceiveRequest{SGEs: []SGE{{Length: 1, Key: 12}}}); err != nil {
		t.Fatal(err)
	}
	if err := a.PostSend(3, SendRequest{Operation: Send, Inline: []byte{9}, Signaled: true}); err != nil {
		t.Fatal(err)
	}
	p, ok := a.NextPacket()
	if !ok {
		t.Fatal("missing initial packet")
	}
	p.Payload[0] = 77
	if err := a.Tick(a.now.Add(time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	if err := b.Receive(packet(t, a)); err != nil {
		t.Fatal(err)
	}
	if err := a.Receive(packet(t, b)); err != nil {
		t.Fatal(err)
	}
	completion(t, a, false, Success)
	completion(t, b, true, Success)
	if mb.data[0] != 9 {
		t.Fatal("consumer mutated transport retry payload")
	}
	if err := b.PostReceive(4, ReceiveRequest{}); err != nil {
		t.Fatal(err)
	}
	if err := a.PostSend(3, SendRequest{Operation: Send, Inline: []byte{}, Signaled: true}); err != nil {
		t.Fatal(err)
	}
	pump(t, a, b)
	if c := completion(t, a, false, Success); c.Length != 0 {
		t.Fatal(c)
	}
	if c := completion(t, b, true, Success); c.Length != 0 {
		t.Fatal(c)
	}
}

func TestTransportByteBudgetAndBadSendKeys(t *testing.T) {
	a, _, _, _ := pair(t, RC)
	a.config.MaxQueuedBytes = 3
	if err := a.PostSend(3, SendRequest{Operation: Send, Inline: []byte{1, 2, 3}}); err != nil {
		t.Fatal(err)
	}
	if err := a.PostSend(3, SendRequest{Operation: Send, Inline: []byte{4}}); !errors.Is(err, ErrCapacity) {
		t.Fatalf("byte quota: %v", err)
	}
	if a.buffered != 3 {
		t.Fatal("quota exceeded")
	}
	a.Reset()
	a, _, _, _ = pair(t, RC)
	if err := a.PostSend(3, SendRequest{Operation: Send, SGEs: []SGE{{Length: 1, Key: 0xffff}}}); err == nil {
		t.Fatal("bad local key accepted")
	}
	if a.Pending() || a.buffered != 0 {
		t.Fatal("rejected work had side effects")
	}
}

func FuzzParse(f *testing.F) {
	seed, err := Marshal(Packet{Opcode: OpSendOnly, PKey: 0xffff, Payload: []byte{1, 2, 3}})
	if err != nil {
		f.Fatal(err)
	}
	f.Add(seed)
	f.Fuzz(func(t *testing.T, data []byte) {
		p, err := Parse(data)
		if err != nil {
			return
		}
		out, err := Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := Parse(out); err != nil {
			t.Fatal(err)
		}
	})
}

func TestSessionMetadataSurvivesRequestRetryAndReplies(t *testing.T) {
	for _, op := range []Operation{Send, Write, Read} {
		t.Run(fmt.Sprint(op), func(t *testing.T) {
			a, b, _, _ := pair(t, RC)
			if err := b.PostReceive(4, ReceiveRequest{WorkID: 9, SGEs: []SGE{{Address: 1024, Length: 512, Key: 12}}}); err != nil {
				t.Fatal(err)
			}
			request := SendRequest{Operation: op, SourceGeneration: 71, DestinationGeneration: 92, RemoteAddress: 1024, RemoteKey: 12, Signaled: true}
			if op == Read {
				request.SGEs = []SGE{{Address: 0, Length: 512, Key: 11}}
			} else {
				request.Inline = make([]byte, 512)
			}
			if err := a.PostSend(3, request); err != nil {
				t.Fatal(err)
			}
			p, ok := a.NextPacket()
			if !ok || p.SourceGeneration != 71 || p.DestinationGeneration != 92 {
				t.Fatalf("request metadata: %+v", p)
			}
			if err := a.Tick(a.now.Add(time.Millisecond)); err != nil {
				t.Fatal(err)
			}
			retry, ok := a.NextPacket()
			if !ok || retry.SourceGeneration != 71 || retry.DestinationGeneration != 92 {
				t.Fatalf("retry metadata: %+v", retry)
			}
			if err := b.Receive(p); err != nil {
				t.Fatal(err)
			}
			reply, ok := b.NextPacket()
			if !ok || reply.SourceGeneration != 92 || reply.DestinationGeneration != 71 {
				t.Fatalf("reply metadata: %+v", reply)
			}
		})
	}
}

func TestDisconnectPreservesUDReceivesAndState(t *testing.T) {
	a, b, _, mb := pair(t, UD)
	// Saturate the packet queue so one accepted UD send remains pending.
	a.config.PacketQueue = 1
	for id := uint64(1); id <= 2; id++ {
		if err := a.PostSend(3, SendRequest{WorkID: id, Operation: Send, DestinationLID: 2, DestinationQPN: 4, QKey: 0x1234, Inline: []byte("lost"), Signaled: true}); err != nil {
			t.Fatal(err)
		}
	}
	if err := b.PostReceive(4, ReceiveRequest{WorkID: 5, SGEs: []SGE{{Address: 0, Length: 20, Key: 12}}}); err != nil {
		t.Fatal(err)
	}
	for _, e := range []*Engine{a, b} {
		if err := e.Disconnect(); err != nil {
			t.Fatal(err)
		}
	}
	for _, test := range []struct {
		e *Engine
		q uint32
	}{{a, 3}, {b, 4}} {
		c, err := test.e.QP(test.q)
		if err != nil || c.State != RTS {
			t.Fatalf("UD lost readiness: %+v %v", c, err)
		}
		if _, ok := test.e.NextPacket(); ok {
			t.Fatal("old packet survived disconnect")
		}
	}
	for id := uint64(1); id <= 2; id++ {
		c, ok := a.NextCompletion()
		if !ok || c.WorkID != id || c.Status != Success {
			t.Fatalf("UD send completion: %+v", c)
		}
	}
	if len(b.qps[4].receives) != 1 || a.buffered != 0 {
		t.Fatal("UD receive/buffer accounting changed")
	}
	if err := a.PostSend(3, SendRequest{Operation: Send, DestinationLID: 2, DestinationQPN: 4, QKey: 0x1234, Inline: []byte("recovered")}); err != nil {
		t.Fatal(err)
	}
	if err := b.Receive(packet(t, a)); err != nil {
		t.Fatal(err)
	}
	c, ok := b.NextCompletion()
	if !ok || c.WorkID != 5 || c.Status != Success || string(mb.data[:9]) != "recovered" {
		t.Fatalf("UD recovery completion: %+v", c)
	}
}

func TestPacketRejectionDiagnosticsIncludeExpectedValues(t *testing.T) {
	for _, test := range []struct {
		name string
		kind QPType
		edit func(*Engine, *Packet)
		want string
	}{
		{"destination-lid", UD, func(_ *Engine, p *Packet) { p.DestinationLID = 9 }, "InfiniBand destination LID does not match\n  queue pair: 0x4\n  system error: expected LID 0x0002; actual LID 0x0009"},
		{"partition", UD, func(_ *Engine, p *Packet) { p.PKey = 0x8001 }, "InfiniBand partition membership does not permit delivery\n  queue pair: 0x4\n  system error: local P_Key 0xffff; packet P_Key 0x8001"},
		{"qkey", UD, func(_ *Engine, p *Packet) { p.QKey = 0x7654 }, "InfiniBand UD Q_Key does not match\n  queue pair: 0x4\n  system error: expected Q_Key 0x00001234; actual Q_Key 0x00007654"},
		{"connected-peer", RC, func(_ *Engine, p *Packet) { p.Opcode = OpSendOnly; p.SourceLID = 7 }, "InfiniBand connected peer does not match\n  queue pair: 0x4\n  system error: expected source LID 0x0001; actual source LID 0x0007; opcode 0x04"},
		{"management-lid", UD, func(e *Engine, p *Packet) {
			q := *e.qps[4]
			q.config.QPN = 0
			e.qps[0] = &q
			p.DestinationQPN = 0
			p.DestinationLID = 9
		}, "InfiniBand management destination LID does not match\n  queue pair: 0x0\n  system error: expected LID 0x0002, 0x0000, or 0xffff; actual LID 0x0009"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, b, _, _ := pair(t, test.kind)
			p := Packet{Opcode: OpUDSendOnly, DestinationLID: 2, SourceLID: 1, DestinationQPN: 4, SourceQPN: 3, PKey: 0xffff, QKey: 0x1234}
			test.edit(b, &p)
			err := b.Receive(p)
			if err == nil || err.Error() != test.want {
				t.Fatalf("diagnostic mismatch:\nactual: %v\nexpected: %s", err, test.want)
			}
		})
	}
}
