// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"

	"github.com/nvidia-dev/vmctl/devices/mlx5/ib/transport"
	"github.com/nvidia-dev/vmctl/internal/diagnostic"
)

func TestInfiniBandQPAllocationLimitStatusAndRecovery(t *testing.T) {
	m, _ := ibFirmwareFixture(t, 0x998)
	// Firmware reserves one of its advertised 64 QPs for kernel UMR. Fill
	// every ordinary QP slot with real CREATE_QP commands, twice, checking
	// that destruction restores capacity without reusing retired QP IDs.
	var previous uint32
	for pass := 0; pass < 2; pass++ {
		ids := make([]uint32, 63)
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
		if len(m.ib.qps) != 63 || len(m.ib.sessions.local) != 63 || len(m.objects) != objects ||
			m.ib.nextQP != next || m.ib.sessions.sequence != sequence {
			t.Fatal("failed allocation changed inventory or QP generations")
		}
		err := m.createInfiniBandQP(in, make([]byte, 16), 0)
		var detail *diagnostic.Error
		if !errors.Is(err, transport.ErrCapacity) || !errors.As(err, &detail) || detail.Code != diagnostic.CodeUnavailable {
			t.Fatalf("capacity failure lost its classification: %v", err)
		}
		want := "InfiniBand QP capacity is exhausted\n  maximum queue pairs: 63\n  allocated queue pairs: 63\n  user context: 0\n  system error: InfiniBand transport capacity is exhausted"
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
		if len(m.ib.qps) != 0 || len(m.ib.sessions.local) != 0 || len(m.objects) != objects-63 {
			t.Fatal("QP capacity was not fully released")
		}
	}
}
