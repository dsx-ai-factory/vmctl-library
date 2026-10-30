// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"bytes"
	"encoding/binary"
	"testing"
	"time"

	"github.com/nvidia-dev/vmctl/devices/mlx5/ib/transport"
)

func ibLocalFixture(t *testing.T, st byte) (*Model, *memory, uint32, uint32) {
	t.Helper()
	m, mem := ibFirmwareFixture(t, 0x711)
	m.ib.port.SetLink(true)
	ibActivate(t, m, 1)
	a := ibCreateQP(t, m, st, false)
	b := a
	if st != 7 && st != 8 {
		b = ibCreateQP(t, m, st, false)
	}
	ibReadyQP(t, m, a, b, 1)
	if b != a {
		ibReadyQP(t, m, b, a, 1)
	}
	return m, mem, a, b
}

func TestInfiniBandLocalUDAndGSINeedNoPeer(t *testing.T) {
	for _, st := range []byte{2, 8} {
		t.Run(map[byte]string{2: "UD", 8: "GSI"}[st], func(t *testing.T) {
			m, mem, a, b := ibLocalFixture(t, st)
			if err := m.ib.engine.PostReceive(b, transport.ReceiveRequest{WorkID: 44, SGEs: []transport.SGE{{Address: 0x70000, Length: 64, Key: 0x144}}}); err != nil {
				t.Fatal(err)
			}
			r := transport.SendRequest{Operation: transport.Send, Inline: []byte("local datagram"), DestinationLID: 1, DestinationQPN: b, QKey: 0x11111111, Signaled: true}
			if err := m.bindInfiniBandSend(m.ib.qps[a], &r); err != nil {
				t.Fatal(err)
			}
			if !r.Local || r.SourceGeneration != m.ib.sessions.local[a] || r.DestinationGeneration != m.ib.sessions.local[b] {
				t.Fatalf("incorrect local binding: %+v", r)
			}
			if err := m.ib.engine.PostSend(a, r); err != nil {
				t.Fatal(err)
			}
			if err := m.HandleEvents(); err != nil {
				t.Fatal(err)
			}
			if string(mem.data[0x70000:0x7000e]) != "local datagram" || m.cqs[1].producer != 1 || m.cqs[2].producer != 1 {
				t.Fatal("local UD failed without a cable")
			}
			if m.ibCounters.tx.packets != 1 || m.ibCounters.rx.packets != 1 {
				t.Fatal("local traffic counters do not match")
			}
		})
	}
}

func TestInfiniBandLocalRCSendReadWrite(t *testing.T) {
	for _, operation := range []transport.Operation{transport.Send, transport.Read, transport.Write} {
		t.Run(map[transport.Operation]string{transport.Send: "send", transport.Read: "read", transport.Write: "write"}[operation], func(t *testing.T) {
			m, mem, a, b := ibLocalFixture(t, 0)
			payload := bytes.Repeat([]byte("local integrity "), 400)
			request := transport.SendRequest{Operation: operation, WorkID: 11, RemoteAddress: 0x70000, RemoteKey: 0x144, Signaled: true}
			if operation == transport.Read {
				copy(mem.data[0x70000:], payload)
				request.SGEs = []transport.SGE{{Address: 0x60000, Length: uint32(len(payload)), Key: 0x144}}
			} else {
				request.Inline = payload
			}
			if operation == transport.Send {
				if err := m.ib.engine.PostReceive(b, transport.ReceiveRequest{WorkID: 99, SGEs: []transport.SGE{{Address: 0x70000, Length: uint32(len(payload)), Key: 0x144}}}); err != nil {
					t.Fatal(err)
				}
			}
			if err := m.bindInfiniBandSend(m.ib.qps[a], &request); err != nil {
				t.Fatal(err)
			}
			if err := m.ib.engine.PostSend(a, request); err != nil {
				t.Fatal(err)
			}
			for i := 0; i < 4; i++ {
				if err := m.HandleEvents(); err != nil {
					t.Fatal(err)
				}
			}
			at := 0x70000
			if operation == transport.Read {
				at = 0x60000
			}
			if !bytes.Equal(mem.data[at:at+len(payload)], payload) || m.cqs[1].producer != 1 {
				t.Fatalf("local RC %d did not complete intact", operation)
			}
			if len(m.ib.sessions.bound) != 0 {
				t.Fatal("local RC bound to remote cable generations")
			}
			if _, ok := m.ib.engine.NextRemotePacket(); ok {
				t.Fatal("local RC reply escaped to cable")
			}
		})
	}
}

func TestInfiniBandLocalGenerationResetRejectsQueuedWrite(t *testing.T) {
	m, mem, a, b := ibLocalFixture(t, 0)
	ibSessionPost(t, m, a, transport.SendRequest{Operation: transport.Write, Inline: []byte("stale local"), RemoteAddress: 0x70000, RemoteKey: 0x144})
	ibSessionResetQP(t, m, b, a, 1)
	before := bytes.Clone(mem.data)
	if err := m.drainInfiniBandLoopback(); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(mem.data, before) {
		t.Fatal("queued local packet reached reset peer")
	}
	if m.ibCounters.rxErrors.packets != 1 {
		t.Fatal("stale local generation was not rejected")
	}
}

func TestInfiniBandLocalTrafficBypassesCableBackpressure(t *testing.T) {
	a, am, b, _, aq, _ := ibPair(t, 2)
	ibPump(t, a, b)
	// Leave a valid remote datagram held by a full native cable.
	ibSessionPost(t, a, aq, transport.SendRequest{Operation: transport.Send, Inline: []byte("remote"), DestinationLID: 2, DestinationQPN: 2, QKey: 0x11111111})
	a.ib.link.(*ibTestCable).full = true
	if err := a.HandleEvents(); err != nil {
		t.Fatal(err)
	}
	if a.ib.pending == nil {
		t.Fatal("missing backpressured packet")
	}
	pending := bytes.Clone(a.ib.pending)
	if err := a.ib.engine.PostReceive(aq, transport.ReceiveRequest{SGEs: []transport.SGE{{Address: 0x70000, Length: 64, Key: 0x144}}}); err != nil {
		t.Fatal(err)
	}
	ibSessionPost(t, a, aq, transport.SendRequest{Operation: transport.Send, Inline: []byte("self"), DestinationLID: 1, DestinationQPN: aq, QKey: 0x11111111})
	if err := a.HandleEvents(); err != nil {
		t.Fatal(err)
	}
	if string(am.data[0x70000:0x70004]) != "self" || !bytes.Equal(a.ib.pending, pending) {
		t.Fatal("cable backpressure blocked or consumed local traffic")
	}
}

func TestInfiniBandLocalBudgetNeverSendsToCable(t *testing.T) {
	a, _, b, _, aq, _ := ibPair(t, 2)
	ibPump(t, a, b)
	for i := 0; i < 200; i++ {
		ibSessionPost(t, a, aq, transport.SendRequest{Operation: transport.Send, Inline: []byte{byte(i)}, DestinationLID: 1, DestinationQPN: aq, QKey: 0x11111111})
	}
	// Keep control announcements out of the accounting interval.
	a.ib.sessions.dirty = false
	a.ib.sessions.lastSnapshot = time.Now()
	b.ib.link.(*ibTestCable).rx = nil
	if err := a.HandleEvents(); err != nil {
		t.Fatal(err)
	}
	for _, frame := range b.ib.link.(*ibTestCable).rx {
		if len(frame) >= ibSessionHeader && frame[8] == ibSessionData {
			t.Fatal("local packet escaped after draining its budget")
		}
	}
	if a.ibCounters.tx.packets != 128 {
		t.Fatalf("local frontend budget not enforced: %d", a.ibCounters.tx.packets)
	}
}

func TestInfiniBandLocalQP0SMA(t *testing.T) {
	m, mem, a, _ := ibLocalFixture(t, 7)
	request := ibManagementRequest()
	request.Payload[1] = 1 // LID-routed local SMP.
	request.Payload[6], request.Payload[7] = 0, 0
	if err := m.ib.engine.PostReceive(a, transport.ReceiveRequest{SGEs: []transport.SGE{{Address: 0x70000, Length: 256, Key: 0x144}}}); err != nil {
		t.Fatal(err)
	}
	ibSessionPost(t, m, a, transport.SendRequest{Operation: transport.Send, Inline: request.Payload, DestinationLID: 1, DestinationQPN: 0})
	if err := m.HandleEvents(); err != nil {
		t.Fatal(err)
	}
	if mem.data[0x70003] != 0x81 || binary.BigEndian.Uint64(mem.data[0x7004c:]) != 0x711 {
		t.Fatal("local SMA response did not reach QP0")
	}
	if len(m.ib.managementTX) != 0 {
		t.Fatal("local SMP response went to cable queue")
	}
}
