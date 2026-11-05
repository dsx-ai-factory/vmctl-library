// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package eswitch

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"testing"

	"github.com/nvidia-dev/vmctl/devices/mlx5/ib/transport"
	"github.com/nvidia-dev/vmctl/internal/diagnostic"
)

func TestInfiniBandQPAllocationLimitStatusAndRecovery(t *testing.T) {
	m, _ := ibFirmwareFixture(t, 0x998)
	// Firmware reserves one of its advertised 128 QPs for kernel UMR. Fill
	// every ordinary QP slot with real CREATE_QP commands, twice, checking
	// that destruction restores capacity without reusing retired QP IDs.
	var previous uint32
	for pass := 0; pass < 2; pass++ {
		ids := make([]uint32, infiniBandMaxQPs)
		for i := range ids {
			ids[i] = ibCreateQP(t, m, 0, false)
			if ids[i] <= previous {
				t.Fatalf("QP identifier reused: previous %d current %d", previous, ids[i])
			}
			previous = ids[i]
		}
		in := make([]byte, 280)
		copy(in[24:256], m.ib.qps[ids[0]].context[:])
		binary.BigEndian.PutUint64(in[272:], 0x50000)
		next, sequence, objects := m.ib.nextQP, m.ib.sessions.sequence, len(m.objects)
		out := firmware(t, m, 0x500, in, 16)
		// Linux cmd_status_to_err maps MLX5_CMD_STAT_LIM_ERR (8) to
		// ENOMEM. BAD_PARAM (3) would incorrectly tell verbs callers EINVAL.
		if out[0] != 8 || !allZero(out[8:]) {
			t.Fatalf("exhausted CREATE_QP returned %x; want limits-exceeded status 8 without an ID", out)
		}
		if len(m.ib.qps) != infiniBandMaxQPs || len(m.ib.sessions.local) != infiniBandMaxQPs || len(m.objects) != objects ||
			m.ib.nextQP != next || m.ib.sessions.sequence != sequence {
			t.Fatal("failed allocation changed inventory or QP generations")
		}
		err := m.createInfiniBandQP(in, make([]byte, 16), 0)
		var detail *diagnostic.Error
		if !errors.Is(err, transport.ErrCapacity) || !errors.As(err, &detail) || detail.Code != diagnostic.CodeUnavailable {
			t.Fatalf("capacity failure lost its classification: %v", err)
		}
		want := fmt.Sprintf("InfiniBand QP capacity is exhausted\n  maximum queue pairs: %d\n  allocated queue pairs: %d\n  user context: 0\n  system error: InfiniBand transport capacity is exhausted", infiniBandMaxQPs, infiniBandMaxQPs)
		if err.Error() != want {
			t.Fatalf("capacity diagnostic:\ngot  %s\nwant %s", err, want)
		}
		// Capacity classification must not hide an invalid transport or a
		// foreign owner's resource request, even while all slots are full.
		bad := bytes.Clone(in)
		bad[25] = 0xff
		if out := firmware(t, m, 0x500, bad, 16); out[0] != 3 {
			t.Fatalf("invalid transport returned status %#x", out[0])
		}
		uid := uint16(mustCommand(t, m, 0xa04, make([]byte, 64)))
		bad = bytes.Clone(in)
		binary.BigEndian.PutUint16(bad[2:4], uid)
		if out := firmware(t, m, 0x500, bad, 16); out[0] != 3 {
			t.Fatalf("foreign resources returned status %#x", out[0])
		}
		ibReadyQP(t, m, ids[0], 99, 2)
		live, err := m.ib.engine.QP(ids[0])
		if err != nil || live.State != transport.RTS {
			t.Fatalf("exhaustion disturbed an existing QP: %+v %v", live, err)
		}
		for _, id := range ids {
			req := make([]byte, 16)
			binary.BigEndian.PutUint32(req[8:12], id)
			mustCommand(t, m, 0x501, req)
			if _, err := m.ib.engine.QP(id); err == nil {
				t.Fatalf("destroyed QP %d remains in the transport", id)
			}
		}
		if len(m.ib.qps) != 0 || len(m.ib.sessions.local) != 0 || len(m.objects) != objects-infiniBandMaxQPs {
			t.Fatal("QP capacity was not fully released")
		}
	}
}

func ibCapacityCQRequest(m *Engine) []byte {
	in := make([]byte, 280)
	copy(in[16:80], m.cqs[1].context[:])
	binary.BigEndian.PutUint64(in[272:], 0x40000)
	return in
}

func ibCapacityQPRequest(pd, cq, uar uint32) []byte {
	in := make([]byte, 280)
	c := in[24:256]
	for name, value := range map[string]uint64{
		"pd": uint64(pd), "uar": uint64(uar), "log_rq_size": 3, "log_rq_stride": 0,
		"log_sq_size": 3, "send_cq": uint64(cq), "recv_cq": uint64(cq), "doorbell": 0x30010,
	} {
		ibSet(c, name, value)
	}
	binary.BigEndian.PutUint64(in[272:], 0x50000)
	return in
}

func TestInfiniBandRetainedClientResourceCapacity(t *testing.T) {
	m, _ := ibFirmwareFixture(t, 0x998)
	// Google's unchanged SendManyWithOneOutstanding keeps all forty pairs
	// in its cleanup tracker until test teardown. Reserve kernel headroom,
	// then retain eighty complete PD/CQ/QP sets simultaneously.
	for i := 0; i < 2; i++ {
		mustCommand(t, m, 0x800, make([]byte, 16))
		mustCommand(t, m, 0x816, make([]byte, 16))
		mustCommand(t, m, 0x400, ibCapacityCQRequest(m))
		ibCreateQP(t, m, 0, false)
	}
	baselineResources := len(m.resources)
	type resources struct{ pd, cq, qp, cqUAR, qpUAR, uid, td uint32 }
	var clients []resources
	for i := 0; i < 80; i++ {
		uid := mustCommand(t, m, 0xa04, make([]byte, 64))
		// mlx5_ib_alloc_ucontext also retains a transport domain per open.
		tdRequest := make([]byte, 16)
		binary.BigEndian.PutUint16(tdRequest[2:4], uint16(uid))
		td := mustCommand(t, m, 0x816, tdRequest)
		// Pinned mlx5 opens a dynamic NC UAR for each context's CQ and a
		// dynamic BF UAR for its first QP. Both fit the existing BAR budget.
		cqUAR := mustCommand(t, m, 0x802, make([]byte, 16))
		qpUAR := mustCommand(t, m, 0x802, make([]byte, 16))
		pd := mustCommand(t, m, 0x800, make([]byte, 16))
		cqRequest := ibCapacityCQRequest(m)
		set(cqRequest[16:80], "cqc", "uar_page", uint64(cqUAR))
		cq := mustCommand(t, m, 0x400, cqRequest)
		qp := mustCommand(t, m, 0x500, ibCapacityQPRequest(pd, cq, qpUAR))
		clients = append(clients, resources{pd, cq, qp, cqUAR, qpUAR, uid, td})
	}
	for _, client := range clients {
		if q, err := m.ib.engine.QP(client.qp); err != nil || q.PD != client.pd {
			t.Fatalf("retained client QP lost its PD: %+v %v", q, err)
		}
		// Resource dependencies remain enforced even with the larger budget.
		req := make([]byte, 16)
		binary.BigEndian.PutUint32(req[8:], client.pd)
		if out := firmware(t, m, 0x801, req, 16); out[0] != 6 {
			t.Fatal("live client PD was released")
		}
		contextRequest := make([]byte, 16)
		binary.BigEndian.PutUint16(contextRequest[10:], uint16(client.uid))
		if out := firmware(t, m, 0xa06, contextRequest, 16); out[0] != 6 || !m.userContexts[uint16(client.uid)] {
			t.Fatal("context was released while its transport domain remained live")
		}
		for _, object := range []struct {
			destroy uint16
			id      uint32
		}{{0x501, client.qp}, {0x401, client.cq}, {0x801, client.pd}, {0x803, client.cqUAR}, {0x803, client.qpUAR}, {0x817, client.td}} {
			if object.destroy == 0x817 {
				binary.BigEndian.PutUint16(req[2:4], uint16(client.uid))
			}
			binary.BigEndian.PutUint32(req[8:], object.id)
			mustCommand(t, m, object.destroy, req)
		}
		clear(req)
		binary.BigEndian.PutUint16(req[10:], uint16(client.uid))
		mustCommand(t, m, 0xa06, req)
	}
	if len(m.ib.qps) != 2 || len(m.cqs) != 4 || len(m.resources) != baselineResources || len(m.userContexts) != 0 {
		t.Fatal("retained client teardown leaked resources")
	}
}

func TestInfiniBandPDAndCQCapacityBounds(t *testing.T) {
	for _, ib := range []bool{false, true} {
		t.Run(fmt.Sprintf("InfiniBand=%t", ib), func(t *testing.T) {
			var m *Engine
			wantPDs, wantCQs, logLimit, logCQ := 63, 4096, uint64(6), uint64(12)
			if ib {
				m, _ = ibFirmwareFixture(t, 0x998)
				wantPDs, wantCQs, logLimit, logCQ = 128, 128, 7, 7
			} else {
				m, _, _ = packetFixture(t)
			}
			// The Ethernet host PF scales CQs with its completion vectors;
			// InfiniBand retains its independently bounded resource pools.
			for _, name := range []string{"log_max_pd", "log_max_cq", "log_max_qp", "log_max_uctx", "log_max_transport_domain"} {
				want := logLimit
				if name == "log_max_cq" {
					want = logCQ
				}
				if got := get(m.caps[:], "cmd_hca_cap", name); got != want {
					t.Fatalf("%s capability = %d, want %d", name, got, want)
				}
			}
			countResources := func(kind uint16) int {
				n := 0
				for key := range m.resources {
					if key.kind == kind {
						n++
					}
				}
				return n
			}
			req := make([]byte, 16)
			for _, kind := range []uint16{0x800, 0x816} {
				var last uint32
				for countResources(kind) < wantPDs {
					last = mustCommand(t, m, kind, make([]byte, 16))
				}
				if out := firmware(t, m, kind, make([]byte, 16), 16); out[0] != 0xf || countResources(kind) != wantPDs {
					t.Fatalf("resource %#x exhaustion changed inventory or returned the wrong status", kind)
				}
				binary.BigEndian.PutUint32(req[8:], last)
				mustCommand(t, m, kind+1, req)
				if id := mustCommand(t, m, kind, make([]byte, 16)); id != last {
					t.Fatalf("resource %#x destruction did not reclaim its capacity", kind)
				}
			}
			cqRequest := ibCapacityCQRequest(m)
			var lastCQ uint32
			for len(m.cqs) < wantCQs {
				lastCQ = mustCommand(t, m, 0x400, cqRequest)
			}
			next := m.nextNICIDs[0x400]
			if out := firmware(t, m, 0x400, cqRequest, 16); out[0] != 0xf || len(m.cqs) != wantCQs || m.nextNICIDs[0x400] != next {
				t.Fatal("CQ exhaustion changed resources or returned the wrong status")
			}
			binary.BigEndian.PutUint32(req[8:], lastCQ)
			mustCommand(t, m, 0x401, req)
			if id := mustCommand(t, m, 0x400, cqRequest); id != lastCQ {
				t.Fatal("CQ destruction did not reclaim its capacity")
			}
			var lastUID uint16
			for len(m.userContexts) < wantPDs {
				lastUID = uint16(mustCommand(t, m, 0xa04, make([]byte, 64)))
			}
			if out := firmware(t, m, 0xa04, make([]byte, 64), 16); out[0] != 0xf || len(m.userContexts) != wantPDs {
				t.Fatal("context exhaustion changed inventory or returned the wrong status")
			}
			clear(req)
			binary.BigEndian.PutUint16(req[10:], lastUID)
			mustCommand(t, m, 0xa06, req)
			if id := mustCommand(t, m, 0xa04, make([]byte, 64)); id != uint32(lastUID) {
				t.Fatal("context destruction did not reclaim its capacity")
			}
		})
	}
}

func TestInfiniBandRetainedQueuesFlushWithinCompletionBudget(t *testing.T) {
	m, _ := ibFirmwareFixture(t, 0x998)
	qps := make([]uint32, 80)
	for i := range qps {
		qps[i] = ibCreateQP(t, m, 0, false)
		ibReadyQP(t, m, qps[i], 0xffff, 2)
	}
	// Empty SENDs/receives exercise the full bounded queue depth without
	// inflating the independent 8 MiB payload-buffer limit. A disconnect
	// can retire every outstanding SQ and RQ entry in a single pass.
	for _, qpn := range qps {
		for i := 0; i < 1024; i++ {
			if err := m.ib.engine.PostReceive(qpn, transport.ReceiveRequest{WorkID: uint64(i)}); err != nil {
				t.Fatal(err)
			}
			if err := m.ib.engine.PostSend(qpn, transport.SendRequest{WorkID: uint64(i), Signaled: true}); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := m.ib.engine.Disconnect(); err != nil {
		t.Fatalf("retained queues exceeded the disconnect completion budget: %v", err)
	}
	counts := make(map[uint32]int)
	for {
		completion, ok := m.ib.engine.NextCompletion()
		if !ok {
			break
		}
		if completion.Status != transport.Flushed && completion.Status != transport.RetryExceeded {
			t.Fatalf("disconnect produced an unexpected completion: %+v", completion)
		}
		counts[completion.QPN]++
	}
	for _, qpn := range qps {
		if counts[qpn] != 2048 {
			t.Fatalf("QP %d retired %d completions, want 2048", qpn, counts[qpn])
		}
	}
}

func TestInfiniBandSessionSnapshotsCoverQPAllocationCapacity(t *testing.T) {
	a, _, b, bm, aq, bq := ibPair(t, 0)
	for len(a.ib.qps) < infiniBandMaxQPs {
		aq = ibCreateQP(t, a, 0, false)
	}
	for len(b.ib.qps) < infiniBandMaxQPs {
		bq = ibCreateQP(t, b, 0, false)
	}
	ibReadyQP(t, a, aq, bq, 2)
	ibReadyQP(t, b, bq, aq, 1)
	for _, pair := range [][2]*Engine{{a, b}, {b, a}} {
		if _, deliver, err := pair[1].receiveInfiniBandSession(pair[0].ib.sessions.snapshot()); err != nil || deliver {
			t.Fatalf("full-capacity peer snapshot: %v", err)
		}
		if len(pair[1].ib.sessions.peer) != infiniBandMaxQPs {
			t.Fatal("full-capacity peer snapshot lost QP lifetimes")
		}
	}
	// The final allocation must remain usable across the cable, including
	// generation binding and authenticated response delivery.
	ibSessionPost(t, a, aq, transport.SendRequest{Operation: transport.Write, Inline: []byte("last QP"), RemoteAddress: 0x70000, RemoteKey: 0x144, Signaled: true})
	ibPump(t, a, b)
	if string(bm.data[0x70000:0x70007]) != "last QP" || a.cqs[1].producer != 1 {
		t.Fatal("last allocated QP failed to transfer and complete")
	}
}
