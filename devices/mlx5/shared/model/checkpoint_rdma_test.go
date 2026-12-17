// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/rc"
	sfstate "github.com/NVIDIA/vmctl/devices/mlx5/shared/subfunction"
	"testing"
	"time"
)

// checkpointRDMARoundTrip exercises the full model serializer. Native adapters
// discard pending network payloads; their error-completion contract is tested
// separately in TestNativeCheckpointFailsOutstandingRDMAWithoutReplay.
func checkpointRDMARoundTrip(t *testing.T, m *Model, mem *memory) (*Model, *memory, *testLink) {
	t.Helper()
	if err := m.Freeze(t.Context()); err != nil {
		t.Fatal(err)
	}
	data, err := m.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	fresh := &memory{data: append([]byte(nil), mem.data...)}
	restored := checkpointTarget(t, m, fresh)
	link := &testLink{}
	restored.link = link
	if err := restored.Deserialize(data); err != nil {
		t.Fatal(err)
	}
	if restored.memory != fresh {
		t.Fatal("stale DMA capability")
	}
	if err := m.Resume(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := restored.Resume(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { m.stopCheckpointTimers(); restored.stopCheckpointTimers() })
	return restored, fresh, link
}
func TestCheckpointRDMAPipelineLossRetryAndCQBackpressure(t *testing.T) {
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
	sender, sm, sl = checkpointRDMARoundTrip(t, sender, sm)
	receiver, rm, rl = checkpointRDMARoundTrip(t, receiver, rm)
	q = sender.rdmaQPs[23]
	if receiver.rdmaQPs[24].window.Len() != 5 {
		t.Fatal("lost out-of-order receive packets")
	}
	q.last = time.Now().Add(-20 * time.Millisecond)
	if err := sender.pumpRDMAAt(time.Now().Add(15 * time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	if len(sl.tx) != 6 {
		t.Fatal("missing retransmit", len(sl.tx))
	}
	if err := receiver.receiveRDMA(sl.tx[0]); err != nil {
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
	sender, sm, sl = checkpointRDMARoundTrip(t, sender, sm)
	q = sender.rdmaQPs[23]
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

func TestCheckpointUDRetainsPostedReceiveAndBackpressuredSend(t *testing.T) {
	for _, sourceResume := range []bool{false, true} {
		t.Run(map[bool]string{false: "restore", true: "source resume"}[sourceResume], func(t *testing.T) {
			m, mem, link, id := udFixture(t)
			payload := postUDSend(m, mem, id, true)
			postUDReceive(mem, 0, 100, 0x144)
			// Block send completion after the datagram has been accepted by the link.
			m.cqs[1].producer = 4
			if err := m.pumpRDMA(); err != nil {
				t.Fatal(err)
			}
			if len(link.tx) != 1 || m.rdmaQPs[id].send == nil {
				t.Fatal("send did not retain pending completion")
			}
			frame := append([]byte(nil), link.tx[0]...)
			original, originalMem, originalLink := m, mem, link
			m, mem, link = checkpointRDMARoundTrip(t, m, mem)
			if sourceResume {
				m, mem, link = original, originalMem, originalLink
				link.tx = nil
			}
			binary.BigEndian.PutUint32(mem.data[0x30000:], 4)
			if err := m.pumpRDMA(); err != nil {
				t.Fatal(err)
			}
			if len(link.tx) != 0 || m.cqs[1].producer != 5 || m.rdmaQPs[id].send != nil {
				t.Fatal("send repeated or completion lost")
			}
			if err := m.receiveRDMA(frame); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(mem.data[0x60028:0x60028+len(payload)], payload) || m.cqs[2].producer != 1 || m.rdmaQPs[id].ud.consumer != 1 {
				t.Fatal("posted UD receive did not survive")
			}
		})
	}
}

func TestCheckpointRDMAFreezeExcludesRetryAndPacingTime(t *testing.T) {
	m, mem, _ := packetFixture(t)
	base := time.Now()
	q := &rdmaQP{state: 3, retries: 9, last: base.Add(-20 * time.Millisecond)}
	q.adaptive.Start(q.last)
	pacer, err := rc.NewPacer(8000)
	if err != nil {
		t.Fatal(err)
	}
	pacer.TryTransmit(base, make([]byte, 1000), func([]byte) bool { return true })
	q.pacer = pacer
	m.rdmaQPs[23] = q
	m.freezeCheckpointClock(base)
	if err := m.Freeze(t.Context()); err != nil {
		t.Fatal(err)
	}
	frozen := m.checkpointFrozenAt
	data, err := m.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	restored := checkpointTarget(t, m, mem)
	if err := restored.Freeze(t.Context()); err != nil {
		t.Fatal(err)
	}
	restored.checkpointFrozenAt = frozen.Add(10 * time.Minute)
	if err := restored.Deserialize(data); err != nil {
		t.Fatal(err)
	}
	for _, candidate := range []*Model{m, restored} {
		candidate.resumeCheckpointClock(frozen.Add(time.Hour))
		got := candidate.rdmaQPs[23]
		if got.last == got.last.Round(0) {
			t.Fatal("restored retry clock has no process-local monotonic origin")
		}
		if age := frozen.Add(time.Hour).Sub(got.last); age != 20*time.Millisecond {
			t.Fatal("lost retry age", age)
		}
		if retry, exhausted := got.adaptive.Poll(frozen.Add(time.Hour)); !retry || exhausted {
			t.Fatal("frozen interval consumed adaptive budget")
		}
		if got.pacer.Ready(frozen.Add(time.Hour)) {
			t.Fatal("frozen interval consumed pacing debt")
		}
		before := got.last
		candidate.resumeCheckpointClock(frozen.Add(2 * time.Hour))
		if !got.last.Equal(before) {
			t.Fatal("resume rebased twice")
		}
	}
}

func TestCheckpointRDMARejectsCorruptSendAtomically(t *testing.T) {
	m, mem, _ := packetFixture(t)
	m.rdmaQPs[23] = &rdmaQP{send: &rdmaSend{blocks: 1, frames: [][]byte{{1}}, sent: 1}}
	data, err := m.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	var state modelCheckpoint
	if err := json.Unmarshal(data, &state); err != nil {
		t.Fatal(err)
	}
	for i := range state.Graph.Nodes {
		n := &state.Graph.Nodes[i]
		if n.Kind == "rdmaSend" {
			var s checkpointrdmaSend
			if err := json.Unmarshal(n.Data, &s); err != nil {
				t.Fatal(err)
			}
			s.Next = i + 1
			n.Data, err = json.Marshal(s)
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	data, err = json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	target := checkpointTarget(t, m, mem)
	target.queue = 123
	if err := target.Deserialize(data); err == nil {
		t.Fatal("accepted cyclic send list")
	}
	if target.queue != 123 {
		t.Fatal("failed restore mutated target")
	}
}

func TestCheckpointRDMAInTenantSFUsesFreshDMA(t *testing.T) {
	for _, cx9 := range []bool{false, true} {
		t.Run(map[bool]string{false: "bf4", true: "cx9"}[cx9], func(t *testing.T) {
			mem := &memory{data: make([]byte, 1<<20)}
			m, err := newModel(mem, cx9)
			if err != nil {
				t.Fatal(err)
			}
			m.ConfigureFunction(true, true, 9, nil)
			m.ConfigureESwitchManager(true)
			if err := m.DeclareSFs(); err != nil {
				t.Fatal(err)
			}
			child, err := newModel(mem, cx9)
			if err != nil {
				t.Fatal(err)
			}
			child.function = SFBaseID + 2
			child.deviceGUID = m.deviceGUID
			m.sfs[2] = subfunction{State: sfstate.State{Value: sfActive, Number: 21}, model: child}
			child.parent = m
			child.sf = &m.sfs[2]
			child.rdmaQPs[23] = &rdmaQP{state: 3, consumer: 17, issued: 19, send: &rdmaSend{blocks: 1, frames: [][]byte{{1, 2, 3}}, sent: 1}}
			restored, fresh, _ := checkpointRDMARoundTrip(t, m, mem)
			got := restored.sfs[2].model
			if got.memory != fresh || got.parent != restored || got.rdmaQPs[23].consumer != 17 || got.rdmaQPs[23].issued != 19 || !bytes.Equal(got.rdmaQPs[23].send.frames[0], []byte{1, 2, 3}) {
				t.Fatal("lost SF RDMA state or retained source DMA")
			}
			got.rdmaQPs[23].send.frames[0][0] = 99
			if child.rdmaQPs[23].send.frames[0][0] != 1 {
				t.Fatal("restored packets alias source")
			}
		})
	}
}

func TestCheckpointRDMARejectsInvalidSourceBeforeFreeze(t *testing.T) {
	m, _, _ := packetFixture(t)
	s := &rdmaSend{blocks: 1}
	s.next = s
	m.rdmaQPs[23] = &rdmaQP{send: s}
	if err := m.Freeze(t.Context()); err == nil {
		t.Fatal("froze a cyclic send chain")
	}
	if !m.checkpointFrozenAt.IsZero() {
		t.Fatal("failed preflight changed source clock")
	}
}

func TestCheckpointRejectedNativeFreezePreservesRetryAge(t *testing.T) {
	m, _, _ := packetFixture(t)
	now := time.Now()
	m.rdmaQPs[23] = &rdmaQP{last: now.Add(-20 * time.Millisecond)}
	// Native has gated callbacks before running component readiness checks.
	m.BeginCheckpointFreeze()
	frozen := m.checkpointFrozenAt
	if frozen.IsZero() {
		t.Fatal("native freeze did not record its gated interval")
	}
	wantAge := frozen.Sub(m.rdmaQPs[23].last)
	m.preboot.Active = true
	if err := m.CheckpointReady(); err == nil {
		t.Fatal("expected unsupported preboot rejection")
	}
	m.resumeCheckpointClock(frozen.Add(time.Minute))
	if age := frozen.Add(time.Minute).Sub(m.rdmaQPs[23].last); age != wantAge {
		t.Fatal("rejected freeze consumed retry budget", age)
	}
}
