// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/rc"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/roce"
	"testing"
	"time"
)

func TestAdaptiveRetryRegisterControlsPacketLoss(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		t.Run(map[bool]string{false: "fixed", true: "adaptive"}[enabled], func(t *testing.T) {
			m, mem, link := packetFixture(t)
			// Configure through the real management register, not a transport test flag.
			m.embedded, m.eswitchManager, m.enabled = true, true, true
			payload := make([]byte, 128)
			payload[3] = 1
			if enabled {
				payload[7] = 1
			}
			if st := m.AccessManagementRegister(0x402c, true, payload); st != 0 {
				t.Fatal(st)
			}
			a := &rdmaSend{psn: 7, frames: [][]byte{{1}, {2}}, blocks: 1}
			a.control[11] = 8
			q := &rdmaQP{state: 3, send: a, issued: 1}
			qpSet(q.context[:], 0x500, 64, 0x30080)
			qpSet(q.context[:], 0x3e8, 24, 1)
			m.rdmaQPs[23] = q
			binary.BigEndian.PutUint32(mem.data[0x30084:], 1)
			now := time.Unix(1, 0)
			pump := func(dt time.Duration) {
				t.Helper()
				if err := m.pumpRDMAAt(now.Add(dt)); err != nil {
					t.Fatal(err)
				}
			}
			pump(0)
			if len(link.tx) != 2 {
				t.Fatal("initial emission", len(link.tx))
			}
			pump(10 * time.Millisecond)
			want := 2
			if enabled {
				want = 4
			}
			if len(link.tx) != want {
				t.Fatal("register did not control loss retry", len(link.tx))
			}
			if enabled {
				pump(20 * time.Millisecond)
				if len(link.tx) != 4 {
					t.Fatal("backoff ignored")
				}
				pump(30 * time.Millisecond)
				if len(link.tx) != 6 {
					t.Fatal("backoff retry missing")
				}
			}
			// A future ACK and a packet from an unexpected peer must not shorten timeout.
			copy(q.context[62:68], []byte{1, 2, 3, 4, 5, 6})
			ack := func(psn uint32, peer [6]byte) {
				t.Helper()
				p := roce.Packet{DestinationMAC: m.port.mac, SourceMAC: peer, Opcode: roce.Ack, QPN: 23, PSN: psn, Syndrome: 0x1f}
				b, _ := roce.Encode(p)
				if err := m.receiveRDMAAt(b, now.Add(35*time.Millisecond)); err != nil {
					t.Fatal(err)
				}
			}
			before := q.adaptive
			ack(9, [6]byte{1, 2, 3, 4, 5, 6})
			ack(7, [6]byte{6, 5, 4, 3, 2, 1})
			if q.adaptive != before || a.index != 0 {
				t.Fatal("invalid ACK changed retry state")
			}
			ack(7, [6]byte{1, 2, 3, 4, 5, 6})
			if a.index != 1 || a.acknowledged {
				t.Fatal("partial ACK")
			}
			if enabled && q.adaptive.Interval() != 20*time.Millisecond {
				t.Fatal("forward progress did not decrease timeout")
			}
			before = q.adaptive
			ack(7, [6]byte{1, 2, 3, 4, 5, 6})
			if q.adaptive != before {
				t.Fatal("duplicate ACK postponed failure")
			}
			// Total deadline wins even after backoff; completion is retry-exceeded.
			if enabled {
				pump(35*time.Millisecond + rc.RetryBudget)
				pump(35*time.Millisecond + rc.RetryBudget)
				if q.state != 6 || mem.data[0x40000+55] != 0x15 {
					t.Fatal("adaptive retry exhaustion")
				}
			}
		})
	}
}

func TestAdaptiveRetryVFInheritsAuthenticatedPFPolicy(t *testing.T) {
	pf, _ := newTestModel(t)
	vf, _ := newTestModel(t)
	vf.parent = pf
	pf.SetRemoteAdaptiveRetransmission(true)
	if !vf.AdaptiveRetransmission() {
		t.Fatal("VF did not inherit PF")
	}
	pf.SetRemoteAdaptiveRetransmission(false)
	if vf.AdaptiveRetransmission() {
		t.Fatal("VF retained revoked policy")
	}
}
func TestAdaptiveRDMAPipelineLossRetryAndCQBackpressure(t *testing.T) {
	sender, sm, sl := packetFixture(t)
	receiver, rm, rl := packetFixture(t)
	sender.portQoS.AdaptiveRetransmission = true
	sender.portQoS.TxWindow = true
	set(receiver.mkeys[1], "mkc", "rw", 1)
	q := &rdmaQP{state: 3, ring: dmaRing{Pages: []uint64{0x70000}, PageShift: 12, LogSize: 3, LogStride: 6}}
	qpSet(q.context[:], 0x28, 24, 1)
	qpSet(q.context[:], 0x40, 3, 4)
	qpSet(q.context[:], 0xa8, 24, 24)
	qpSet(q.context[:], 0x3e8, 24, 1)
	qpSet(q.context[:], 0x500, 64, 0x30080)
	qpSet(q.context[:], 0x3c8, 24, 0xfffffe)
	copy(q.context[62:68], receiver.port.mac[:])
	sender.rdmaQPs[23] = q
	rq := &rdmaQP{state: 3}
	qpSet(rq.context[:], 0x28, 24, 1)
	qpSet(rq.context[:], 0x491, 1, 1)
	qpSet(rq.context[:], 0xa8, 24, 23)
	rq.window.Reset(0xfffffe)
	receiver.rdmaQPs[24] = rq
	for i := 0; i < 6; i++ {
		w := sm.data[0x70000+i*64 : 0x70000+i*64+48]
		w[3] = 8
		binary.BigEndian.PutUint16(w[1:], uint16(i))
		binary.BigEndian.PutUint32(w[4:], 23<<8|3)
		w[11] = 8
		binary.BigEndian.PutUint64(w[16:], uint64(0x60000+i*4))
		binary.BigEndian.PutUint32(w[24:], 0x144)
		binary.BigEndian.PutUint32(w[32:], 4)
		binary.BigEndian.PutUint32(w[36:], 0x144)
		binary.BigEndian.PutUint64(w[40:], uint64(0x80000+i*4))
		copy(sm.data[0x80000+i*4:], []byte{byte(i + 1), 2, 3, 4})
	}
	binary.BigEndian.PutUint32(sm.data[0x30084:], 6)
	if err := sender.pumpRDMA(); err != nil {
		t.Fatal(err)
	}
	if len(sl.tx) != 6 {
		t.Fatal("WQEs did not pipeline", len(sl.tx))
	}
	for _, i := range []int{5, 3, 4, 2, 1, 1} {
		if err := receiver.receiveRDMA(sl.tx[i]); err != nil {
			t.Fatal(err)
		}
	}
	for _, ack := range rl.tx {
		if err := sender.receiveRDMA(ack); err != nil {
			t.Fatal(err)
		}
	}
	if q.send.index != 0 || !allZero(rm.data[0x60000:0x60018]) {
		t.Fatal("hole allowed ACK or DMA progress")
	}
	q.last = time.Now().Add(-20 * time.Millisecond)
	if err := sender.pumpRDMAAt(time.Now().Add(15 * time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	if len(sl.tx) != 12 {
		t.Fatal("missing retransmit", len(sl.tx))
	}
	if err := receiver.receiveRDMA(sl.tx[6]); err != nil {
		t.Fatal(err)
	}
	if err := sender.receiveRDMA(rl.tx[len(rl.tx)-1]); err != nil {
		t.Fatal(err)
	}
	if err := sender.pumpRDMA(); err != nil {
		t.Fatal(err)
	}
	if sender.cqs[1].producer != 4 || q.send == nil || !q.send.acknowledged {
		t.Fatal("CQ capacity did not stop retirement")
	}
	q.last = time.Now().Add(-time.Second)
	q.retries = 7
	if err := sender.pumpRDMA(); err != nil {
		t.Fatal(err)
	}
	if q.send.failure != 0 || q.state != 3 {
		t.Fatal("CQ pressure produced network timeout")
	}
	for i := 0; i < 4; i++ {
		if got := binary.BigEndian.Uint16(sm.data[0x40000+i*64+60:]); got != uint16(i) {
			t.Fatal("completion order", got)
		}
	}
	binary.BigEndian.PutUint32(sm.data[0x30000:], 4)
	if err := sender.pumpRDMA(); err != nil {
		t.Fatal(err)
	}
	if q.send != nil || sender.cqs[1].producer != 6 || !bytes.Equal(rm.data[0x60000:0x60018], sm.data[0x80000:0x80018]) {
		t.Fatal("completion/data after retry")
	}
}

func TestAdaptiveEnableAfterFixedACKProgress(t *testing.T) {
	m, mem, _ := packetFixture(t)
	now := time.Unix(2, 0)
	a := &rdmaSend{frames: [][]byte{{1}, {2}}, sent: 2, blocks: 1}
	q := &rdmaQP{state: 3, send: a, issued: 1, last: now.Add(-time.Second)}
	q.adaptive.Start(now.Add(-time.Second))
	qpSet(q.context[:], 0x500, 64, 0x30080)
	qpSet(q.context[:], 0x3e8, 24, 1)
	m.rdmaQPs[23] = q
	binary.BigEndian.PutUint32(mem.data[0x30084:], 1)
	p := roce.Packet{DestinationMAC: m.port.mac, Opcode: roce.Ack, QPN: 23, PSN: 0, Syndrome: 0x1f}
	wire, _ := roce.Encode(p)
	if err := m.receiveRDMAAt(wire, now); err != nil {
		t.Fatal(err)
	}
	m.SetRemoteAdaptiveRetransmission(true)
	if err := m.pumpRDMAAt(now.Add(time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	if a.failure != 0 || a.index != 1 {
		t.Fatal("enabling adaptive retry inherited stale fixed-mode timer")
	}
}

func TestAdaptiveNewFlightAfterCQStall(t *testing.T) {
	m, mem, link := packetFixture(t)
	m.SetRemoteAdaptiveRetransmission(true)
	now := time.Unix(2, 0)
	a := &rdmaSend{frames: [][]byte{{1}}, sent: 1, index: 1, acknowledged: true, blocks: 1}
	a.control[11] = 8
	b := &rdmaSend{frames: [][]byte{{2}}, blocks: 1, counter: 1}
	b.control[11] = 8
	a.next = b
	q := &rdmaQP{state: 3, send: a, issued: 2, last: now.Add(-time.Second)}
	q.adaptive.Start(now.Add(-time.Second))
	qpSet(q.context[:], 0x500, 64, 0x30080)
	qpSet(q.context[:], 0x3e8, 24, 1)
	m.rdmaQPs[23] = q
	binary.BigEndian.PutUint32(mem.data[0x30084:], 2)
	m.cqs[1].producer = 4
	if err := m.pumpRDMAAt(now); err != nil {
		t.Fatal(err)
	}
	if len(link.tx) != 1 || q.send != a {
		t.Fatal("expected new flight with CQ still stalled")
	}
	if err := m.pumpRDMAAt(now.Add(time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	if b.failure != 0 {
		t.Fatal("new flight inherited expired deadline from acknowledged CQ-stalled flight")
	}
}
