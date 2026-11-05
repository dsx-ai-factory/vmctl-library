// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package eswitch

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"log"
	"strings"
	"testing"

	"github.com/nvidia-dev/vmctl/devices/mlx5/ib/transport"
)

func ibCompletionFixture(t *testing.T) (*Engine, *memory, uint32) {
	t.Helper()
	m, mem := ibFirmwareFixture(t, 0x991)
	qpn := ibCreateQP(t, m, 2, false)
	ibReadyQP(t, m, qpn, 9, 2)
	if err := m.ib.engine.PostSend(qpn, transport.SendRequest{WorkID: 0x0a00000003, Operation: transport.Send,
		Inline: []byte{1, 2, 3}, Signaled: true, DestinationQPN: 9, DestinationLID: 2}); err != nil {
		t.Fatal(err)
	}
	return m, mem, qpn
}

func TestInfiniBandCompletionRetainedBeforeOwnership(t *testing.T) {
	for _, phase := range []string{"consumer", "payload", "ownership"} {
		t.Run(phase, func(t *testing.T) {
			m, mem, _ := ibCompletionFixture(t)
			switch phase {
			case "consumer":
				mem.failRead = 0x30000
			case "payload":
				mem.failWrite = 0x40000
			case "ownership":
				mem.failWrite = 0x4003f
			}
			if err := m.drainInfiniBandCompletions(); !errors.Is(err, errMemory) {
				t.Fatalf("DMA failure lost: %v", err)
			}
			if m.ib.completion == nil || m.cqs[1].producer != 0 {
				t.Fatal("unpublished completion was consumed")
			}
			mem.failRead, mem.failWrite = ^uint64(0), ^uint64(0)
			if err := m.drainInfiniBandCompletions(); err != nil {
				t.Fatal(err)
			}
			if m.ib.completion != nil || m.cqs[1].producer != 1 {
				t.Fatal("completion could not retry")
			}
			if binary.BigEndian.Uint16(mem.data[0x4003c:]) != 3 {
				t.Fatal("retry changed WQE counter")
			}
			if err := m.drainInfiniBandCompletions(); err != nil {
				t.Fatal(err)
			}
			if m.cqs[1].producer != 1 {
				t.Fatal("completion repeated")
			}
		})
	}
}

func TestInfiniBandPublishedCompletionOnlyRetriesNotification(t *testing.T) {
	m, mem, _ := ibCompletionFixture(t)
	m.cqs[1].armed = true
	eq := m.eqs[byte(get32(m.cqs[1].context[:], "cqc", "c_eqn_or_apu_element"))]
	mem.failWrite = eq.pages[0]
	if err := m.drainInfiniBandCompletions(); !errors.Is(err, errMemory) {
		t.Fatalf("EQ failure lost: %v", err)
	}
	if m.ib.completion != nil || m.cqs[1].producer != 1 || eq.producer != 0 {
		t.Fatal("published CQE retained for replay")
	}
	mem.failWrite = ^uint64(0)
	if err := m.drainInfiniBandCompletions(); err != nil {
		t.Fatal(err)
	}
	if m.cqs[1].producer != 1 || eq.producer != 1 || m.cqs[1].armed {
		t.Fatal("notification retry rewrote CQE or remained lost")
	}
}

func TestInfiniBandCQOverrunPoisonsEveryReferencingQP(t *testing.T) {
	m, mem, qpn := ibCompletionFixture(t)
	second := ibCreateQP(t, m, 2, false)
	ibReadyQP(t, m, second, 10, 3)
	cq := m.cqs[1]
	cq.producer = 1 << cq.ring.logSize
	eq := m.eqs[byte(get32(cq.context[:], "cqc", "c_eqn_or_apu_element"))]
	eq.mask[0] |= 1 << 4
	mem.failWrite = eq.pages[0]
	if err := m.drainInfiniBandCompletions(); !errors.Is(err, errMemory) {
		t.Fatalf("CQ fault event DMA failure lost: %v", err)
	}
	if m.ib.completion == nil || m.ib.faultedCQs[1] {
		t.Fatal("unreported CQ fault consumed completion")
	}
	mem.failWrite = ^uint64(0)
	if err := m.drainInfiniBandCompletions(); err != nil {
		t.Fatal(err)
	}
	if m.ib.completion != nil || !m.ib.faultedCQs[1] || eq.producer != 1 {
		t.Fatal("CQ fault did not publish exactly one event")
	}
	// Linux's mlx5_eqe_cq_err is distinct from mlx5_eqe_comp: CQN is at
	// EQE byte 32, and CQ-overrun syndrome 1 is at byte 43. Check the exact
	// wire bytes independently of the emitter so the kernel can find this CQ.
	var wantEvent [64]byte
	wantEvent[1], wantEvent[35], wantEvent[43] = 4, 1, 1
	gotEvent := mem.data[eq.pages[0] : eq.pages[0]+64]
	if !bytes.Equal(gotEvent, wantEvent[:]) {
		t.Fatalf("CQ error EQE layout: got %x want %x", gotEvent, wantEvent)
	}
	for _, id := range []uint32{qpn, second} {
		q, err := m.ib.engine.QP(id)
		if err != nil || q.State != transport.Error {
			t.Fatalf("QP %d still active after shared CQ failed: %+v %v", id, q, err)
		}
	}
	// Freeing space cannot revive a CQ that reported an overrun.
	binary.BigEndian.PutUint32(mem.data[0x30000:], cq.producer)
	done, err := m.completeInfiniBand(transport.Completion{QPN: qpn, WorkID: 7})
	if err != nil || !done || cq.producer != 16 || eq.producer != 1 {
		t.Fatal("faulted CQ resumed successful completions")
	}
}

func TestInfiniBandInvalidSendReportsOnceAndFlushesFollowingWQE(t *testing.T) {
	m, mem := ibFirmwareFixture(t, 0x991)
	qpn := ibCreateQP(t, m, 0, false)
	ibReadyQP(t, m, qpn, 9, 2)
	q := m.ib.qps[qpn]
	first := mem.data[0x50080:0x500c0]
	first[3] = 0xff
	binary.BigEndian.PutUint32(first[4:], qpn<<8|1)
	second := mem.data[0x500c0:0x50100]
	second[3] = 0x0a
	binary.BigEndian.PutUint16(second[1:], 1)
	binary.BigEndian.PutUint32(second[4:], qpn<<8|1)
	var output bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&output)
	t.Cleanup(func() { log.SetOutput(previous) })
	accepted, err := m.postInfiniBandSend(q, 2)
	if err != nil || !accepted {
		t.Fatalf("bad send handling: %v %v", accepted, err)
	}
	if q.sendConsumer != 1 || q.config.State != transport.Error {
		t.Fatal("invalid WQE skipped the remaining ring")
	}
	accepted, err = m.postInfiniBandSend(q, 2)
	if err != nil || !accepted || q.sendConsumer != 2 {
		t.Fatalf("following WQE did not flush: %v %v", accepted, err)
	}
	if m.cqs[1].producer != 2 || mem.data[0x40037] != 2 || mem.data[0x40077] != 5 {
		t.Fatal("local-op and flush CQEs missing")
	}
	if strings.Count(output.String(), "unsupported InfiniBand work request opcode") != 1 {
		t.Fatalf("diagnostic repeated: %s", output.String())
	}
}

func TestInfiniBandDirectErrorCompletionCommitsBeforeNotification(t *testing.T) {
	m, mem := ibFirmwareFixture(t, 0x991)
	qpn := ibCreateQP(t, m, 0, false)
	ibReadyQP(t, m, qpn, 9, 2)
	q := m.ib.qps[qpn]
	w := mem.data[0x50080:0x500c0]
	w[3] = 0xff
	binary.BigEndian.PutUint32(w[4:], qpn<<8|1)
	m.cqs[1].armed = true
	eq := m.eqs[byte(get32(m.cqs[1].context[:], "cqc", "c_eqn_or_apu_element"))]
	mem.failWrite = eq.pages[0]
	accepted, err := m.postInfiniBandSend(q, 1)
	if !accepted || !errors.Is(err, errMemory) {
		t.Fatalf("publication result: %v %v", accepted, err)
	}
	if q.sendConsumer != 1 || q.config.State != transport.Error || m.cqs[1].producer != 1 {
		t.Fatal("published error CQE did not commit WQE")
	}
	mem.failWrite = ^uint64(0)
	if err := m.drainInfiniBandCompletions(); err != nil {
		t.Fatal(err)
	}
	if m.cqs[1].producer != 1 || eq.producer != 1 {
		t.Fatal("retry duplicated error CQE")
	}
}

func TestInfiniBandZeroLengthReceiveQueueIsNotPolled(t *testing.T) {
	m, mem := ibFirmwareFixture(t, 0x991)
	qpn := ibCreateQP(t, m, 0, true)
	ibReadyQP(t, m, qpn, 9, 2)
	// The unused receive half of the doorbell is not a queue producer.
	binary.BigEndian.PutUint32(mem.data[0x30010:], 0xffff)
	if err := m.pollInfiniBandQueues(); err != nil {
		t.Fatal(err)
	}
	if m.ib.qps[qpn].config.State != transport.RTS || m.ib.qps[qpn].receiveConsumer != 0 {
		t.Fatal("zero-length RQ was interpreted as a ring")
	}
}

func TestInfiniBandQueueDecoderRejectsTruncation(t *testing.T) {
	q := &infiniBandQP{}
	for n := 0; n < 16; n++ {
		if _, err := decodeInfiniBandSend(q, make([]byte, n), 0); err == nil {
			t.Fatalf("accepted %d-byte WQE", n)
		}
	}
}

func TestInfiniBandLocalSendProtectionCompletion(t *testing.T) {
	for _, test := range []struct {
		name   string
		opcode byte
		edit   func(*Engine, []byte)
	}{
		{"stale-lkey", 0x0a, func(_ *Engine, sge []byte) { binary.BigEndian.PutUint32(sge[4:], 0x145) }},
		{"wrong-pd", 0x0a, func(m *Engine, _ []byte) { set(m.mkeys[1], "mkc", "pd", 99) }},
		{"send-without-local-read", 0x0a, func(m *Engine, _ []byte) { set(m.mkeys[1], "mkc", "lr", 0) }},
		{"read-without-local-write", 0x10, func(m *Engine, _ []byte) { set(m.mkeys[1], "mkc", "lw", 0) }},
		{"overflowing-local-range", 0x0a, func(_ *Engine, sge []byte) { binary.BigEndian.PutUint64(sge[8:], ^uint64(0)-3) }},
	} {
		t.Run(test.name, func(t *testing.T) {
			a, am, b, _, aq, _ := ibPair(t, 0)
			ibPump(t, a, b)
			w := am.data[0x50080:0x500c0]
			w[3], w[11] = test.opcode, 8
			offset, ds := 16, uint32(2)
			if test.opcode == 0x10 {
				offset, ds = 32, 3
				binary.BigEndian.PutUint64(w[16:], 0x70000)
				binary.BigEndian.PutUint32(w[24:], 0x144)
			}
			binary.BigEndian.PutUint32(w[4:], aq<<8|ds)
			ibSGE(w[offset:], 0x60000, 16)
			test.edit(a, w[offset:])
			done, err := a.postInfiniBandSend(a.ib.qps[aq], 1)
			if err != nil || !done {
				t.Fatalf("send error retirement: done=%v err=%v", done, err)
			}
			if a.cqs[1].producer != 1 || am.data[0x40037] != 4 || am.data[0x4003f]>>4 != 0xd {
				t.Fatalf("expected local protection CQE: %x", am.data[0x40000:0x40040])
			}
			if a.ib.qps[aq].config.State != transport.Error {
				t.Fatal("protection failure did not stop QP")
			}
			if _, ok := a.ib.engine.NextPacket(); ok {
				t.Fatal("invalid local memory produced a packet")
			}
		})
	}
}

func TestInfiniBandResetAndDestroyRetireUnpublishedCompletions(t *testing.T) {
	for _, op := range []uint16{0x50a, 0x501} {
		t.Run(map[uint16]string{0x50a: "reset", 0x501: "destroy"}[op], func(t *testing.T) {
			m, mem, qpn := ibCompletionFixture(t)
			mem.failRead = 0x30000
			if err := m.drainInfiniBandCompletions(); !errors.Is(err, errMemory) {
				t.Fatalf("CQ DMA failure: %v", err)
			}
			if m.ib.completion == nil {
				t.Fatal("completion was not retained for retry")
			}
			// A second completion remains inside the engine rather than the adapter.
			if err := m.ib.engine.PostSend(qpn, transport.SendRequest{WorkID: 4, Operation: transport.Send, Inline: []byte("old"), Signaled: true, DestinationQPN: 9, DestinationLID: 2}); err != nil {
				t.Fatal(err)
			}
			other := ibCreateQP(t, m, 2, false)
			ibReadyQP(t, m, other, 10, 2)
			if err := m.ib.engine.PostSend(other, transport.SendRequest{WorkID: 64, Operation: transport.Send, Inline: []byte("unrelated"), Signaled: true, DestinationQPN: 10, DestinationLID: 2}); err != nil {
				t.Fatal(err)
			}
			in := make([]byte, 16)
			binary.BigEndian.PutUint32(in[8:], qpn)
			mustCommand(t, m, op, in)
			if m.ib.completion != nil {
				t.Fatal("old lifecycle completion survived reset/destroy")
			}
			if op == 0x50a {
				ibReadyQP(t, m, qpn, 9, 2)
			}
			mem.failRead = ^uint64(0)
			if err := m.drainInfiniBandCompletions(); err != nil {
				t.Fatal(err)
			}
			if m.cqs[1].producer != 1 || binary.BigEndian.Uint16(mem.data[0x4003c:]) != 64 {
				t.Fatalf("reset lost unrelated CQE or published old CQE: %x", mem.data[0x40000:0x40040])
			}
		})
	}
}

func TestInfiniBandErroredQPDoesNotTransmitPendingWrite(t *testing.T) {
	a, _, b, bm, aq, _ := ibPair(t, 0)
	ibPump(t, a, b)
	a.ib.link.(*ibTestCable).full = true
	ibSessionPost(t, a, aq, transport.SendRequest{Operation: transport.Write, Inline: []byte("late DMA"), RemoteAddress: 0x70000, RemoteKey: 0x144})
	if err := a.HandleEvents(); err != nil {
		t.Fatal(err)
	}
	if a.ib.pending == nil {
		t.Fatal("missing pending write")
	}
	if err := a.enterInfiniBandError(a.ib.qps[aq]); err != nil {
		t.Fatal(err)
	}
	a.ib.link.(*ibTestCable).full = false
	ibPump(t, a, b)
	if string(bm.data[0x70000:0x70008]) == "late DMA" {
		t.Fatal("QP ERROR transmitted previously backpressured RDMA write")
	}
}
func TestInfiniBandSendFailureCompletionsStayInOrder(t *testing.T) {
	a, am, b, _, aq, _ := ibPair(t, 0)
	ibPump(t, a, b)
	w := am.data[0x50080:0x500c0]
	w[3], w[11] = 0x08, 8
	binary.BigEndian.PutUint32(w[4:], aq<<8|3)
	binary.BigEndian.PutUint64(w[16:], 0x70000)
	binary.BigEndian.PutUint32(w[24:], 0x144)
	ibSGE(w[32:], 0x60000, 16)
	w = am.data[0x500c0:0x50100]
	w[3], w[11] = 0xff, 8
	binary.BigEndian.PutUint16(w[1:], 1)
	binary.BigEndian.PutUint32(w[4:], aq<<8|1)
	for i := 0; i < 2; i++ {
		if _, err := a.postInfiniBandSend(a.ib.qps[aq], 2); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.drainInfiniBandCompletions(); err != nil {
		t.Fatal(err)
	}
	if a.cqs[1].producer != 2 {
		t.Fatalf("completion count=%d", a.cqs[1].producer)
	}
	first := binary.BigEndian.Uint16(am.data[0x4003c:])
	second := binary.BigEndian.Uint16(am.data[0x4007c:])
	if first != 0 || second != 1 {
		t.Fatalf("SQ error CQEs reordered: WQE %d before WQE %d", first, second)
	}
}

func TestInfiniBandSendFailureOrderSurvivesCQBackpressure(t *testing.T) {
	a, am, b, _, aq, _ := ibPair(t, 0)
	ibPump(t, a, b)
	// WQE0 is still waiting for its ACK when WQE1 fails local validation.
	ibSessionPost(t, a, aq, transport.SendRequest{WorkID: 0, Operation: transport.Write, Inline: []byte("earlier"), RemoteAddress: 0x70000, RemoteKey: 0x144, Signaled: true})
	q := a.ib.qps[aq]
	q.sendConsumer = 1
	for index := 1; index < 3; index++ {
		w := am.data[0x50080+64*index : 0x500c0+64*index]
		w[3], w[11] = 0xff, 8
		binary.BigEndian.PutUint16(w[1:], uint16(index))
		binary.BigEndian.PutUint32(w[4:], aq<<8|1)
	}
	am.failRead = 0x30000
	if done, err := a.postInfiniBandSend(q, 3); !done || !errors.Is(err, errMemory) {
		t.Fatalf("queued error retirement: %v %v", done, err)
	}
	if q.sendConsumer != 2 || a.ib.completion == nil {
		t.Fatal("failed CQ write did not retain ordered completion")
	}
	if done, err := a.postInfiniBandSend(q, 3); !done || !errors.Is(err, errMemory) {
		t.Fatalf("queued flush retirement: %v %v", done, err)
	}
	am.failRead = ^uint64(0)
	if err := a.drainInfiniBandCompletions(); err != nil {
		t.Fatal(err)
	}
	if a.cqs[1].producer != 3 {
		t.Fatalf("completion count %d", a.cqs[1].producer)
	}
	for index, status := range []byte{5, 2, 5} {
		cqe := am.data[0x40000+64*index : 0x40040+64*index]
		if got := binary.BigEndian.Uint16(cqe[60:]); got != uint16(index) || cqe[55] != status {
			t.Fatalf("CQE%d counter=%d status=%d", index, got, cqe[55])
		}
	}
}

func TestInfiniBandMaximumAdvertisedSendSGEs(t *testing.T) {
	for _, test := range []struct {
		name   string
		opcode byte
		sges   int
	}{{"send-31", 0x0a, 31}, {"write-30", 0x08, 30}, {"read-30", 0x10, 30}} {
		t.Run(test.name, func(t *testing.T) {
			a, am, b, bm, aq, _ := ibPair(t, 0)
			var payload []byte
			for i := 0; i < test.sges; i++ {
				segment := bytes.Repeat([]byte{byte(i + 1)}, 513)
				payload = append(payload, segment...)
				address := 0x60000 + 1024*i
				for at := address; at < address+1024; at++ {
					am.data[at] = 0xee
				}
				if test.opcode != 0x10 {
					copy(am.data[address:], segment)
				}
			}
			if test.opcode == 0x10 {
				copy(bm.data[0x70000:], payload)
			}
			if test.opcode == 0x0a {
				ibSGE(bm.data[0x50000:], 0x70000, uint32(len(payload)))
				binary.BigEndian.PutUint32(bm.data[0x30010:], 1)
			}
			w := am.data[0x50080:0x50280]
			w[3], w[11] = test.opcode, 8
			binary.BigEndian.PutUint32(w[4:], aq<<8|32)
			offset := 16
			if test.opcode != 0x0a {
				offset = 32
				binary.BigEndian.PutUint64(w[16:], 0x70000)
				binary.BigEndian.PutUint32(w[24:], 0x144)
			}
			for i := 0; i < test.sges; i++ {
				ibSGE(w[offset+16*i:], uint64(0x60000+1024*i), 513)
			}
			binary.BigEndian.PutUint32(am.data[0x30014:], 8)
			a.ringSQ(2, aq)
			ibPump(t, a, b)
			if a.cqs[1].producer != 1 || am.data[0x4003f] != 0 {
				t.Fatalf("max-SGE operation failed: %x", am.data[0x40000:0x40040])
			}
			if test.opcode == 0x10 {
				var got []byte
				for i := 0; i < test.sges; i++ {
					address := 0x60000 + 1024*i
					got = append(got, am.data[address:address+513]...)
					if am.data[address+513] != 0xee {
						t.Fatal("READ exceeded SGE range")
					}
				}
				if !bytes.Equal(got, payload) {
					t.Fatal("READ scatter integrity mismatch")
				}
			} else if !bytes.Equal(bm.data[0x70000:0x70000+len(payload)], payload) {
				t.Fatal("SEND/WRITE gather integrity mismatch")
			}
		})
	}
}

func TestInfiniBandSendAndReceiveDescriptorLimits(t *testing.T) {
	for _, receive := range []bool{false, true} {
		limit := 31
		if receive {
			limit = 8
		}
		data := make([]byte, (limit+1)*16)
		for i := 0; i <= limit; i++ {
			ibSGE(data[i*16:], uint64(0x60000+i), 1)
		}
		if got, err := decodeInfiniBandSGEs(data[:limit*16], receive); err != nil || len(got) != limit {
			t.Fatalf("limit=%d accepted=%d err=%v", limit, len(got), err)
		}
		_, err := decodeInfiniBandSGEs(data, receive)
		want := fmt.Sprintf("InfiniBand scatter list exceeds its descriptor limit\n  system error: maximum %d actual %d", limit, limit+1)
		if err == nil || err.Error() != want {
			t.Fatalf("limit diagnostic: %v", err)
		}
	}
}

func TestInfiniBandEngineErrorInvalidatesSerializedPacket(t *testing.T) {
	a, _, b, _, aq, _ := ibPair(t, 0)
	ibPump(t, a, b)
	a.ib.link.(*ibTestCable).full = true
	ibSessionPost(t, a, aq, transport.SendRequest{Operation: transport.Write, Inline: []byte("saved"), RemoteAddress: 0x70000, RemoteKey: 0x144})
	if err := a.HandleEvents(); err != nil {
		t.Fatal(err)
	}
	saved := bytes.Clone(a.ib.pending)
	if !a.currentInfiniBandSession(saved) {
		t.Fatal("live packet was rejected")
	}
	config, err := a.ib.engine.QP(aq)
	if err != nil {
		t.Fatal(err)
	}
	config.State = transport.Error
	if err := a.ib.engine.ModifyQP(config); err != nil {
		t.Fatal(err)
	}
	// The transport can fail asynchronously on ACK/retry processing before the
	// adapter polls QP state again. Its old q.config must not authorize output.
	if a.ib.qps[aq].config.State != transport.RTS {
		t.Fatal("fixture did not preserve stale adapter state")
	}
	if a.currentInfiniBandSession(saved) {
		t.Fatal("engine ERROR left an old serialized write transmittable")
	}
}
