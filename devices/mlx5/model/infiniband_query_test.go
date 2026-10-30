// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"testing"

	"github.com/nvidia-dev/vmctl/devices/mlx5/ib/transport"
)

func ibQPQueryRequest(uid uint16, qpn uint32, size int) []byte {
	in := make([]byte, size)
	binary.BigEndian.PutUint16(in[2:4], uid)
	binary.BigEndian.PutUint32(in[8:12], qpn)
	return in
}

// Create all dependencies with the same user context through the firmware
// interface, then bring that user's RC QP to RTS with nonzero PSNs.
func ibOwnedQueryFixture(t *testing.T) (*Model, uint16, uint32) {
	t.Helper()
	m, _ := ibFirmwareFixture(t, 0x7400)
	uid := uint16(mustCommand(t, m, 0xa04, make([]byte, 64)))
	alloc := ibQPQueryRequest(uid, 0, 16)
	pd := mustCommand(t, m, 0x800, alloc)
	uar := mustCommand(t, m, 0x802, alloc)
	cqIn := ibQPQueryRequest(uid, 0, 280)
	copy(cqIn[16:80], m.cqs[1].context[:])
	set(cqIn[16:80], "cqc", "uar_page", uint64(uar))
	set(cqIn[16:80], "cqc", "dbr_addr", 0x30020)
	binary.BigEndian.PutUint64(cqIn[272:], 0x42000)
	cq := mustCommand(t, m, 0x400, cqIn)
	in := ibQPQueryRequest(uid, 0, 280)
	for name, value := range map[string]uint64{
		"pd": uint64(pd), "uar": uint64(uar), "log_rq_size": 3, "log_sq_size": 3,
		"send_cq": uint64(cq), "recv_cq": uint64(cq), "doorbell": 0x30030,
	} {
		ibSet(in[24:256], name, value)
	}
	binary.BigEndian.PutUint64(in[272:], 0x51000)
	qpn := mustCommand(t, m, 0x500, in)
	for _, step := range []struct {
		op     uint16
		fields map[string]uint64
	}{
		{0x502, map[string]uint64{"mtu": 5, "port": 1}},
		{0x503, map[string]uint64{"mtu": 5, "port": 1, "remote_qpn": 99, "rlid": 2, "recv_psn": 0x456789}},
		{0x504, map[string]uint64{"send_psn": 0x123456, "retry": 3, "rnr_retry": 2, "ack_timeout": 20}},
	} {
		in = ibQPQueryRequest(uid, qpn, 272)
		for name, value := range step.fields {
			ibSet(in[24:256], name, value)
		}
		mustCommand(t, m, step.op, in)
	}
	return m, uid, qpn
}

func TestInfiniBandQueryQPAllowsKernelQueryOfUserQP(t *testing.T) {
	m, uid, qpn := ibOwnedQueryFixture(t)
	before := *m.ib.qps[qpn]
	owned := firmware(t, m, 0x50b, ibQPQueryRequest(uid, qpn, 16), 272)
	if owned[0] != 0 {
		t.Fatalf("owner QUERY_QP status %#x", owned[0])
	}
	// Linux v7.0 mlx5_core_qp_query() leaves UID zero even for a user QP.
	kernel := firmware(t, m, 0x50b, ibQPQueryRequest(0, qpn, 16), 272)
	if kernel[0] != 0 {
		t.Fatalf("kernel QUERY_QP of user %d QP %d: status %#x", uid, qpn, kernel[0])
	}
	if !bytes.Equal(kernel, owned) {
		t.Fatalf("kernel and owner queries differ: kernel %x owner %x", kernel, owned)
	}
	for name, want := range map[string]uint64{
		"state": uint64(transport.RTS), "remote_qpn": 99, "rlid": 2,
		"send_psn": 0x123456, "recv_psn": 0x456789,
	} {
		if got := ibGet(kernel[24:256], name); got != want {
			t.Errorf("QUERY_QP %s=%#x want %#x", name, got, want)
		}
	}
	q := m.ib.qps[qpn]
	if q.owner != before.owner || q.context != before.context || q.config != before.config {
		t.Fatal("read-only query changed QP ownership, context, or transport configuration")
	}
	current, err := m.ib.engine.QP(qpn)
	if err != nil {
		t.Fatal(err)
	}
	if current.State != transport.RTS || current.SendPSN != 0x123456 || current.ReceivePSN != 0x456789 {
		t.Fatalf("query changed live QP: %+v", current)
	}
}

func TestInfiniBandQueryQPEnforcesNonKernelOwnershipAndShape(t *testing.T) {
	m, uid, qpn := ibOwnedQueryFixture(t)
	other := uint16(mustCommand(t, m, 0xa04, make([]byte, 64)))
	for _, test := range []struct {
		name   string
		uid    uint16
		qpn    uint32
		inSize int
		outLen int
		status byte
	}{
		{"foreign user", other, qpn, 16, 272, 5},
		{"unknown user", 0xffff, qpn, 16, 272, 3},
		{"unknown QP", 0, qpn + 1, 16, 272, 5},
		{"long kernel request", 0, qpn, 32, 272, 0x51},
		{"short kernel output", 0, qpn, 16, 256, 0x51},
		{"long owner request", uid, qpn, 32, 272, 0x51},
	} {
		t.Run(test.name, func(t *testing.T) {
			out := firmware(t, m, 0x50b, ibQPQueryRequest(test.uid, test.qpn, test.inSize), test.outLen)
			if out[0] != test.status {
				t.Fatalf("QUERY_QP status %#x want %#x", out[0], test.status)
			}
			if !allZero(out[16:]) {
				t.Fatal("rejected query exposed QP context")
			}
		})
	}
	// A foreign user also cannot inspect a kernel-owned QP.
	kernelQP := ibCreateQP(t, m, 0, false)
	if out := firmware(t, m, 0x50b, ibQPQueryRequest(other, kernelQP, 16), 272); out[0] != 5 {
		t.Fatalf("foreign query of kernel QP status %#x", out[0])
	}
}

func TestInfiniBandKernelQueryExceptionDoesNotAuthorizeMutations(t *testing.T) {
	m, uid, qpn := ibOwnedQueryFixture(t)
	other := uint16(mustCommand(t, m, 0xa04, make([]byte, 64)))
	before := m.ib.qps[qpn].context
	for _, requester := range []uint16{0, other} {
		for _, op := range []uint16{0x501, 0x502, 0x503, 0x504, 0x505, 0x507, 0x50a, 0x50e} {
			t.Run(fmt.Sprintf("uid%d/op%x", requester, op), func(t *testing.T) {
				size := 272
				if op == 0x501 || op == 0x507 || op == 0x50a {
					size = 16
				}
				out := firmware(t, m, op, ibQPQueryRequest(requester, qpn, size), 16)
				if out[0] != 5 {
					t.Fatalf("foreign mutation status %#x want 5", out[0])
				}
				q := m.ib.qps[qpn]
				if q == nil || q.owner != uid || q.context != before || q.config.State != transport.RTS {
					t.Fatal("foreign mutation changed QP")
				}
			})
		}
	}
	// The owner still can reset and destroy after the kernel has queried it.
	mustCommand(t, m, 0x50a, ibQPQueryRequest(uid, qpn, 16))
	query := firmware(t, m, 0x50b, ibQPQueryRequest(0, qpn, 16), 272)
	if query[0] != 0 || ibGet(query[24:256], "state") != 0 {
		t.Fatalf("kernel query after owner reset: %x", query)
	}
	mustCommand(t, m, 0x501, ibQPQueryRequest(uid, qpn, 16))
	if query = firmware(t, m, 0x50b, ibQPQueryRequest(0, qpn, 16), 272); query[0] != 5 {
		t.Fatalf("kernel query after owner destroy status %#x", query[0])
	}
}
