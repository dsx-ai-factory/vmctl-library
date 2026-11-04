// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package transport

import (
	"bytes"
	"fmt"
	"testing"
	"time"
)

func ucDrainPackets(t *testing.T, e *Engine) []Packet {
	t.Helper()
	var packets []Packet
	for n := 0; n < 1000; n++ {
		if err := e.Tick(e.now); err != nil {
			t.Fatal(err)
		}
		p, ok := e.NextPacket()
		if !ok {
			if e.Pending() {
				t.Fatal("UC unexpectedly waited for a remote response")
			}
			return packets
		}
		wire, err := Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		p, err = Parse(wire)
		if err != nil {
			t.Fatal(err)
		}
		if !isUCOpcode(p.Opcode) || p.AckRequest {
			t.Fatalf("UC emitted opcode=%#x ack-request=%v", p.Opcode, p.AckRequest)
		}
		packets = append(packets, p)
	}
	t.Fatal("UC packet generation did not finish")
	return nil
}

func TestUCSendWriteAcrossSegments(t *testing.T) {
	for _, op := range []Operation{Send, Write} {
		for _, size := range []int{0, 1, 256, 257, 4097} {
			t.Run(fmt.Sprintf("operation-%d-size-%d", op, size), func(t *testing.T) {
				a, b, ma, mb := pair(t, UC)
				for i := range ma.data[:size] {
					ma.data[i] = byte(i*17 + 3)
				}
				if op == Send {
					if err := b.PostReceive(4, ReceiveRequest{WorkID: 99, SGEs: []SGE{{Address: 4096, Length: uint32(size), Key: 12}}}); err != nil {
						t.Fatal(err)
					}
				}
				if err := a.PostSend(3, SendRequest{WorkID: 77, Operation: op, SGEs: []SGE{{Length: uint32(size), Key: 11}}, RemoteAddress: 4096, RemoteKey: 12, Signaled: true}); err != nil {
					t.Fatal(err)
				}
				packets := ucDrainPackets(t, a)
				wantCount := max(1, (size+255)/256)
				if len(packets) != wantCount {
					t.Fatalf("segments=%d want=%d", len(packets), wantCount)
				}
				c := completion(t, a, false, Success)
				if c.WorkID != 77 || c.Length != uint32(size) {
					t.Fatalf("send completion: %+v", c)
				}
				for i, p := range packets {
					if p.PSN != uint32(i) {
						t.Fatalf("segment %d PSN=%d", i, p.PSN)
					}
					if err := b.Receive(p); err != nil {
						t.Fatal(err)
					}
				}
				if !bytes.Equal(mb.data[4096:4096+size], ma.data[:size]) {
					t.Fatal("UC payload differs")
				}
				if op == Send {
					c = completion(t, b, true, Success)
					if c.WorkID != 99 || c.Length != uint32(size) {
						t.Fatalf("receive completion: %+v", c)
					}
				} else if _, ok := b.NextCompletion(); ok {
					t.Fatal("UC WRITE generated a receive completion")
				}
				if _, ok := b.NextPacket(); ok {
					t.Fatal("UC responder emitted an acknowledgement")
				}
			})
		}
	}
}

func TestUCLostSegmentReusesReceiveAndResynchronizes(t *testing.T) {
	for _, lost := range []int{0, 1, 2} {
		t.Run(fmt.Sprintf("drop-%d", lost), func(t *testing.T) {
			a, b, _, mb := pair(t, UC)
			for i := uint64(0); i < 2; i++ {
				if err := b.PostReceive(4, ReceiveRequest{WorkID: 91 + i, SGEs: []SGE{{Address: 4096 + i*1024, Length: 1024, Key: 12}}}); err != nil {
					t.Fatal(err)
				}
			}
			if err := a.PostSend(3, SendRequest{WorkID: 71, Operation: Send, Inline: bytes.Repeat([]byte{0xcc}, 600), Signaled: true}); err != nil {
				t.Fatal(err)
			}
			for i, p := range ucDrainPackets(t, a) {
				if i != lost {
					if err := b.Receive(p); err != nil {
						t.Fatal(err)
					}
				}
			}
			completion(t, a, false, Success)
			if _, ok := b.NextCompletion(); ok {
				t.Fatal("incomplete UC SEND completed")
			}
			if err := a.Tick(a.now.Add(time.Hour)); err != nil {
				t.Fatal(err)
			}
			if a.Pending() || len(a.packets) != 0 || len(b.packets) != 0 {
				t.Fatal("UC loss triggered retries or acknowledgements")
			}
			for i, text := range []string{"first receive reused", "second receive preserved"} {
				if err := a.PostSend(3, SendRequest{Operation: Send, Inline: []byte(text)}); err != nil {
					t.Fatal(err)
				}
				for _, p := range ucDrainPackets(t, a) {
					if err := b.Receive(p); err != nil {
						t.Fatal(err)
					}
				}
				c := completion(t, b, true, Success)
				if c.WorkID != uint64(91+i) || string(mb.data[4096+i*1024:4096+i*1024+len(text)]) != text {
					t.Fatal("loss consumed or reordered a posted receive")
				}
			}
			if b.qps[4].config.State != RTS {
				t.Fatal("UC loss poisoned responder")
			}
		})
	}
}

func TestUCOlderFirstOrOnlyEstablishesNewMessage(t *testing.T) {
	// Linux RXE check_psn accepts a UC START packet at any PSN after a
	// mismatch; only RC guarantees duplicate suppression. Exercise both
	// FIRST and ONLY so a future RC-style duplicate check does not break UC
	// resynchronization after a sequence gap or wrap.
	for _, size := range []int{1, 257} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			a, b, _, mb := pair(t, UC)
			for i := uint64(0); i < 2; i++ {
				if err := b.PostReceive(4, ReceiveRequest{WorkID: 91 + i, SGEs: []SGE{{Address: 4096 + i*1024, Length: uint32(size), Key: 12}}}); err != nil {
					t.Fatal(err)
				}
			}
			payload := bytes.Repeat([]byte{0x76}, size)
			if err := a.PostSend(3, SendRequest{Operation: Send, Inline: payload}); err != nil {
				t.Fatal(err)
			}
			packets := ucDrainPackets(t, a)
			for i := 0; i < 2; i++ {
				for _, p := range packets {
					if err := b.Receive(p); err != nil {
						t.Fatal(err)
					}
				}
				c := completion(t, b, true, Success)
				if c.WorkID != uint64(91+i) || !bytes.Equal(mb.data[4096+i*1024:4096+i*1024+size], payload) {
					t.Fatal("older UC START did not establish the next receive message")
				}
			}
			if len(b.packets) != 0 || b.qps[4].receivePSN != uint32(len(packets)) {
				t.Fatal("UC resynchronization acknowledged or changed the expected PSN")
			}
		})
	}
}

func TestUCDropsMissingReceiveAndRemoteAccessFailure(t *testing.T) {
	a, b, _, mb := pair(t, UC)
	for index, request := range []SendRequest{
		{Operation: Send, Inline: []byte("no receive")},
		{Operation: Write, Inline: []byte("invalid rkey"), RemoteAddress: 4096, RemoteKey: 13},
		{Operation: Write, Inline: bytes.Repeat([]byte{1}, 600), RemoteAddress: 4096, RemoteKey: 12},
	} {
		request.Signaled = true
		mb.access[RemoteWrite] = false
		if err := a.PostSend(3, request); err != nil {
			t.Fatal(err)
		}
		for segment, p := range ucDrainPackets(t, a) {
			err := b.Receive(p)
			wantDiagnostic := index != 0 && segment == 0
			if (err != nil) != wantDiagnostic {
				t.Fatalf("request=%d segment=%d diagnostic=%v", index, segment, err)
			}
		}
		completion(t, a, false, Success)
		if b.qps[4].config.State != RTS || len(b.completions) != 0 || len(b.packets) != 0 || mb.writes != 0 {
			t.Fatal("UC drop reported remote success/error or performed unauthorized DMA")
		}
	}
	mb.access[RemoteWrite] = true
	if err := a.PostSend(3, SendRequest{Operation: Write, Inline: []byte("valid"), RemoteAddress: 4096, RemoteKey: 12}); err != nil {
		t.Fatal(err)
	}
	for _, p := range ucDrainPackets(t, a) {
		if err := b.Receive(p); err != nil {
			t.Fatal(err)
		}
	}
	if string(mb.data[4096:4101]) != "valid" {
		t.Fatal("UC WRITE could not resume after dropped messages")
	}
}

func TestUCPSNWrapAndPacketBackpressure(t *testing.T) {
	a, _, _, _ := pair(t, UC)
	a.config.PacketQueue = 1
	a.qps[3].sendPSN = PSNMask
	if err := a.PostSend(3, SendRequest{Operation: Write, Inline: bytes.Repeat([]byte{7}, 257), RemoteKey: 12, Signaled: true}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if err := a.Tick(a.now.Add(time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	if len(a.packets) != 1 || len(a.completions) != 0 || a.qps[3].sendPSN != 0 {
		t.Fatal("backpressure advanced an unemitted UC segment")
	}
	packets := ucDrainPackets(t, a)
	if len(packets) != 2 || packets[0].PSN != PSNMask || packets[1].PSN != 0 || packets[0].Opcode != OpUCWriteFirst || packets[1].Opcode != OpUCWriteLast {
		t.Fatalf("wrapped UC segments: %+v", packets)
	}
	completion(t, a, false, Success)
	if a.buffered != 0 || a.qps[3].sendPSN != 1 {
		t.Fatal("completed UC work retained data or wrong PSN")
	}
}

func TestUCRejectsReadAndTransportMismatch(t *testing.T) {
	a, b, _, _ := pair(t, UC)
	if err := a.PostSend(3, SendRequest{Operation: Read, SGEs: []SGE{{Length: 8, Key: 11}}, RemoteKey: 12}); err == nil || a.Pending() {
		t.Fatal("UC accepted RDMA READ")
	}
	p := Packet{Opcode: OpSendOnly, SourceLID: 1, DestinationLID: 2, DestinationQPN: 4, PKey: 0xffff, Payload: []byte("wrong transport")}
	if err := b.Receive(p); err == nil || len(b.packets) != 0 {
		t.Fatal("UC accepted/acknowledged an RC opcode")
	}
	_, rc, _, _ := pair(t, RC)
	p.Opcode = OpUCSendOnly
	if err := rc.Receive(p); err == nil || len(rc.packets) != 0 || rc.qps[4].config.State != RTS {
		t.Fatal("RC accepted UC opcode or generated a transport response")
	}
}

func TestUCWriteLossDoesNotRetryOrApplyTail(t *testing.T) {
	a, b, _, mb := pair(t, UC)
	if err := a.PostSend(3, SendRequest{Operation: Write, Inline: bytes.Repeat([]byte{0x5a}, 600), RemoteAddress: 4096, RemoteKey: 12, Signaled: true}); err != nil {
		t.Fatal(err)
	}
	packets := ucDrainPackets(t, a)
	for _, index := range []int{0, 2} {
		if err := b.Receive(packets[index]); err != nil {
			t.Fatal(err)
		}
	}
	completion(t, a, false, Success)
	if !bytes.Equal(mb.data[4096:4352], bytes.Repeat([]byte{0x5a}, 256)) || !bytes.Equal(mb.data[4352:4696], make([]byte, 344)) {
		t.Fatal("UC WRITE gap did not retain only the delivered prefix")
	}
	if err := b.Receive(packets[1]); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(mb.data[4352:4696], make([]byte, 344)) {
		t.Fatal("late continuation resumed a discarded UC WRITE")
	}
	if err := a.Tick(a.now.Add(time.Hour)); err != nil || a.Pending() || len(b.packets) != 0 {
		t.Fatalf("UC WRITE loss triggered retry/response: %v", err)
	}
}

func TestUCDisconnectFlushesIncompleteReceiveOnce(t *testing.T) {
	a, b, _, _ := pair(t, UC)
	for i := uint64(0); i < 2; i++ {
		if err := b.PostReceive(4, ReceiveRequest{WorkID: 80 + i, SGEs: []SGE{{Address: i * 1024, Length: 1024, Key: 12}}}); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.PostSend(3, SendRequest{Operation: Send, Inline: bytes.Repeat([]byte{1}, 600)}); err != nil {
		t.Fatal(err)
	}
	if err := b.Receive(packet(t, a)); err != nil {
		t.Fatal(err)
	}
	if err := b.Disconnect(); err != nil {
		t.Fatal(err)
	}
	for i := uint64(0); i < 2; i++ {
		c := completion(t, b, true, Flushed)
		if c.WorkID != 80+i {
			t.Fatalf("disconnect flush order: %+v", c)
		}
	}
	if len(b.completions) != 0 || len(b.packets) != 0 || b.qps[4].incoming != nil || len(b.qps[4].receives) != 0 {
		t.Fatal("disconnect retained or duplicated UC receive work")
	}
}
