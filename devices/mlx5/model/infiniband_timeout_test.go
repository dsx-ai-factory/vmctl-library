// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"encoding/binary"
	"testing"
	"time"
)

func TestInfiniBandACKTimeoutEncoding(t *testing.T) {
	m, uid, qpn := ibOwnedQueryFixture(t)
	// Start with a finite timeout, disable it, then exercise every finite value
	// and disable it again. Zero means infinite, not 4.096 microseconds.
	for value := uint64(0); value <= 32; value++ {
		encoded := value % 32
		in := ibQPQueryRequest(uid, qpn, 272)
		binary.BigEndian.PutUint32(in[16:20], 1<<14)
		ibSet(in[24:256], "ack_timeout", encoded)
		mustCommand(t, m, 0x505, in)
		var want time.Duration
		if encoded != 0 {
			want = (4096 * time.Nanosecond) << encoded
		}
		current, err := m.ib.engine.QP(qpn)
		if err != nil || current.Timeout != want || m.ib.qps[qpn].config.Timeout != want {
			t.Fatalf("ACK timeout %d: engine=%v model=%v want=%v error=%v", encoded, current.Timeout, m.ib.qps[qpn].config.Timeout, want, err)
		}
		out := firmware(t, m, 0x50b, ibQPQueryRequest(uid, qpn, 16), 272)
		if out[0] != 0 || ibGet(out[24:256], "ack_timeout") != encoded {
			t.Fatalf("ACK timeout %d query mismatch: %x", encoded, out)
		}
	}
}
