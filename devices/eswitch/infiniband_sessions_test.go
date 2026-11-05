// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package eswitch

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"
	"time"

	"github.com/nvidia-dev/vmctl/devices/mlx5/ib/transport"
)

func ibSessionResetQP(t *testing.T, m *Engine, qpn, remote uint32, lid uint16) {
	t.Helper()
	in := make([]byte, 16)
	binary.BigEndian.PutUint32(in[8:12], qpn)
	mustCommand(t, m, 0x50a, in)
	ibReadyQP(t, m, qpn, remote, lid)
}

func ibSessionPost(t *testing.T, m *Engine, qpn uint32, request transport.SendRequest) {
	t.Helper()
	if err := m.bindInfiniBandSend(m.ib.qps[qpn], &request); err != nil {
		t.Fatal(err)
	}
	if err := m.ib.engine.PostSend(qpn, request); err != nil {
		t.Fatal(err)
	}
}

func TestInfiniBandSessionDropsDelayedPayloadAfterReset(t *testing.T) {
	for _, dequeue := range []bool{false, true} {
		t.Run(map[bool]string{false: "before-dequeue", true: "already-serialized"}[dequeue], func(t *testing.T) {
			a, _, b, bm, aq, bq := ibPair(t, 0)
			ibPump(t, a, b)
			ibSessionPost(t, a, aq, transport.SendRequest{Operation: transport.Write, Inline: []byte("old lifetime"), RemoteAddress: 0x70000, RemoteKey: 0x144})
			var saved []byte
			if dequeue {
				p, ok := a.ib.engine.NextPacket()
				if !ok {
					t.Fatal("missing packet")
				}
				var err error
				saved, err = marshalInfiniBandSession(p)
				if err != nil {
					t.Fatal(err)
				}
			}
			oldGeneration := b.ib.sessions.local[bq]
			ibSessionResetQP(t, b, bq, aq, 1)
			if b.ib.sessions.local[bq] == oldGeneration {
				t.Fatal("QP reset reused generation")
			}
			if !dequeue {
				p, ok := a.ib.engine.NextPacket()
				if !ok {
					t.Fatal("missing queued packet")
				}
				if p.DestinationGeneration != oldGeneration {
					t.Fatal("queued work rebound to new peer")
				}
				var err error
				saved, err = marshalInfiniBandSession(p)
				if err != nil {
					t.Fatal(err)
				}
			}
			before := bytes.Clone(bm.data)
			if _, deliver, err := b.receiveInfiniBandSession(saved); err == nil || deliver {
				t.Fatal("stale packet admitted")
			}
			if !bytes.Equal(before, bm.data) {
				t.Fatal("stale packet accessed guest memory")
			}
		})
	}
}

func TestInfiniBandSessionDropsDelayedACKAfterReset(t *testing.T) {
	a, _, b, _, aq, bq := ibPair(t, 0)
	ibPump(t, a, b)
	ibSessionPost(t, a, aq, transport.SendRequest{Operation: transport.Write, Inline: []byte("old"), RemoteAddress: 0x70000, RemoteKey: 0x144, Signaled: true})
	p, ok := a.ib.engine.NextPacket()
	if !ok {
		t.Fatal("missing write")
	}
	wire, err := marshalInfiniBandSession(p)
	if err != nil {
		t.Fatal(err)
	}
	received, deliver, err := b.receiveInfiniBandSession(wire)
	if err != nil || !deliver {
		t.Fatalf("request rejected %v", err)
	}
	if err := b.ib.engine.Receive(received); err != nil {
		t.Fatal(err)
	}
	ack, ok := b.ib.engine.NextPacket()
	if !ok {
		t.Fatal("missing ACK")
	}
	delayed, err := marshalInfiniBandSession(ack)
	if err != nil {
		t.Fatal(err)
	}
	ibSessionResetQP(t, a, aq, bq, 2)
	ibSessionResetQP(t, b, bq, aq, 1)
	ibPump(t, a, b)
	ibSessionPost(t, a, aq, transport.SendRequest{Operation: transport.Write, Inline: []byte("new"), RemoteAddress: 0x70000, RemoteKey: 0x144, Signaled: true})
	if _, deliver, err := a.receiveInfiniBandSession(delayed); err == nil || deliver {
		t.Fatal("old ACK admitted to new PSN zero request")
	}
	if _, ok := a.ib.engine.NextCompletion(); ok {
		t.Fatal("old ACK completed new send")
	}
	ibPump(t, a, b)
	if a.cqs[1].producer != 1 {
		t.Fatalf("new send did not complete: %d", a.cqs[1].producer)
	}
}

func TestInfiniBandSessionResetDiscardsPendingSourceOnly(t *testing.T) {
	a, _, b, _, aq, bq := ibPair(t, 0)
	ibPump(t, a, b)
	ibSessionPost(t, a, aq, transport.SendRequest{Operation: transport.Write, Inline: []byte("pending"), RemoteAddress: 0x70000, RemoteKey: 0x144})
	p, ok := a.ib.engine.NextPacket()
	if !ok {
		t.Fatal("missing write")
	}
	pending, err := marshalInfiniBandSession(p)
	if err != nil {
		t.Fatal(err)
	}
	a.ib.pending = pending
	ibSessionResetQP(t, a, aq, bq, 2)
	if a.ib.pending != nil {
		t.Fatal("reset preserved serialized old packet")
	}
	// A snapshot for another peer QP must not fault this local RC QP.
	fake := newInfiniBandSessions()
	fake.sequence = b.ib.sessions.sequence + 1
	for id, gen := range b.ib.sessions.local {
		fake.local[id] = gen
	}
	fake.local[123] = fake.sequence
	if _, _, err := a.receiveInfiniBandSession(fake.snapshot()); err != nil {
		t.Fatal(err)
	}
	if a.ib.qps[aq].config.State != transport.RTS {
		t.Fatal("unrelated QP announcement changed RC state")
	}
}

func TestInfiniBandSessionSnapshotsBoundedAndRetireGenerations(t *testing.T) {
	m, _ := ibFirmwareFixture(t, 0x123)
	peer := newInfiniBandSessions()
	for i := 0; i < 1000; i++ {
		peer.sequence++
		peer.local = map[uint32]uint64{uint32(i): peer.sequence}
		snapshot := peer.snapshot()
		if _, deliver, err := m.receiveInfiniBandSession(snapshot); err != nil || deliver {
			t.Fatalf("snapshot: %v", err)
		}
		if len(m.ib.sessions.peer) != 1 {
			t.Fatal("retired peer QPs accumulated")
		}
	}
	stale := peer.snapshot()
	peer.sequence++
	clear(peer.local)
	if _, _, err := m.receiveInfiniBandSession(peer.snapshot()); err != nil {
		t.Fatal(err)
	}
	if _, _, err := m.receiveInfiniBandSession(stale); err != nil {
		t.Fatal(err)
	}
	if len(m.ib.sessions.peer) != 0 {
		t.Fatal("old snapshot restored retired QP")
	}
	for n := 0; n < ibSessionHeader; n++ {
		if _, _, err := m.receiveInfiniBandSession(stale[:n]); err == nil {
			t.Fatalf("accepted truncated envelope %d", n)
		}
	}
}

func TestInfiniBandSessionUDSurvivesPeerQPResetAndLinkRecovery(t *testing.T) {
	a, _, b, bm, aq, bq := ibPair(t, 2)
	ibPump(t, a, b)
	if err := b.ib.engine.PostReceive(bq, transport.ReceiveRequest{WorkID: 4, SGEs: []transport.SGE{{Address: 0x70000, Length: 32, Key: 0x144}}}); err != nil {
		t.Fatal(err)
	}
	ibSessionResetQP(t, a, aq, bq, 2)
	ibPump(t, a, b)
	if b.ib.qps[bq].config.State != transport.RTS {
		t.Fatal("UD errored when remote QP reset")
	}
	for _, m := range []*Engine{a, b} {
		m.ib.link.(*ibTestCable).up = false
		if err := m.HandleEvents(); err != nil {
			t.Fatal(err)
		}
	}
	for _, m := range []*Engine{a, b} {
		m.ib.link.(*ibTestCable).up = true
		if err := m.HandleEvents(); err != nil {
			t.Fatal(err)
		}
	}
	ibActivate(t, a, 1)
	ibActivate(t, b, 2)
	ibPump(t, a, b)
	if b.ib.qps[bq].config.State != transport.RTS {
		t.Fatal("UD errored across reconnect")
	}
	ibSessionPost(t, a, aq, transport.SendRequest{Operation: transport.Send, Inline: []byte("recovered"), DestinationQPN: bq, DestinationLID: 2, QKey: 0x11111111})
	ibPump(t, a, b)
	if string(bm.data[0x70000:0x70009]) != "recovered" || b.cqs[2].producer != 1 {
		t.Fatal("posted UD receive did not survive reconnect")
	}
}

func TestInfiniBandSessionQP0SMARecoversWithPostedReceive(t *testing.T) {
	a, am, b, _, aq, _ := ibPair(t, 7)
	ibPump(t, a, b)
	if err := a.ib.engine.PostReceive(aq, transport.ReceiveRequest{SGEs: []transport.SGE{{Address: 0x70000, Length: 256, Key: 0x144}}}); err != nil {
		t.Fatal(err)
	}
	for _, m := range []*Engine{a, b} {
		m.ib.link.(*ibTestCable).up = false
		if err := m.HandleEvents(); err != nil {
			t.Fatal(err)
		}
	}
	for _, m := range []*Engine{a, b} {
		m.ib.link.(*ibTestCable).up = true
		if err := m.HandleEvents(); err != nil {
			t.Fatal(err)
		}
	}
	ibPump(t, a, b)
	request := ibManagementRequest()
	ibSessionPost(t, a, aq, transport.SendRequest{Operation: transport.Send, Inline: request.Payload, DestinationQPN: 0, DestinationLID: 0xffff})
	ibPump(t, a, b)
	if a.cqs[2].producer != 1 || am.data[0x70003] != 0x81 {
		t.Fatal("QP0 posted receive failed to receive SMA response after reconnect")
	}
	if a.ib.qps[aq].config.State != transport.RTS {
		t.Fatal("management QP entered ERROR")
	}
}

func TestInfiniBandAbsentDestinationHasBoundedDiscovery(t *testing.T) {
	a, _, b, _, aq, _ := ibPair(t, 2)
	ibPump(t, a, b)
	request := transport.SendRequest{Operation: transport.Send, Inline: []byte("missing"), DestinationQPN: 999, DestinationLID: 2, Signaled: true}
	if err := a.bindInfiniBandSend(a.ib.qps[aq], &request); !errors.Is(err, transport.ErrCapacity) {
		t.Fatalf("discovery did not wait: %v", err)
	}
	a.ib.sessions.waiting[aq] = time.Now().Add(-time.Second)
	if err := a.bindInfiniBandSend(a.ib.qps[aq], &request); err != nil {
		t.Fatal(err)
	}
	if request.DestinationGeneration != 0 || len(a.ib.sessions.waiting) != 0 {
		t.Fatal("absent destination was rebound or wait state leaked")
	}
	if err := a.ib.engine.PostSend(aq, request); err != nil {
		t.Fatal(err)
	}
	a.ib.sessions.peer[999] = 999
	p, ok := a.ib.engine.NextPacket()
	if !ok {
		t.Fatal("missing accepted UD packet")
	}
	wire, err := marshalInfiniBandSession(p)
	if err != nil {
		t.Fatal(err)
	}
	if m := a.currentInfiniBandSession(wire); m {
		t.Fatal("UD admitted before discovery was rebound to a new QP")
	}
	c, ok := a.ib.engine.NextCompletion()
	if !ok || c.Status != transport.Success {
		t.Fatalf("absent UD destination did not complete locally: %+v", c)
	}
}

func TestInfiniBandSessionControlFramesDoNotCountAsPackets(t *testing.T) {
	a, _, b, _, _, _ := ibPair(t, 2)
	ibPump(t, a, b)
	before := a.ibCounters
	bad := b.ib.sessions.snapshot()
	bad[9] = 0xff
	a.ib.link.(*ibTestCable).rx = append(a.ib.link.(*ibTestCable).rx, bad)
	if err := a.HandleEvents(); err != nil {
		t.Fatal(err)
	}
	if a.ibCounters != before {
		t.Fatal("malformed control snapshot counted as IB packet")
	}
	peer := newInfiniBandSessions()
	peer.sequence = 1000
	for i := uint32(0); i <= ibSessionMaxQPs; i++ {
		peer.local[i] = uint64(i) + 2
	}
	if _, _, err := a.receiveInfiniBandSession(peer.snapshot()); err == nil {
		t.Fatal("accepted an over-capacity peer QP snapshot")
	}
	if len(a.ib.sessions.peer) != 1 {
		t.Fatal("rejected snapshot replaced bounded peer state")
	}
}
