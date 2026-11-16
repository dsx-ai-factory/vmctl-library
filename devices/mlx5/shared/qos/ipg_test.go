// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package qos

import (
	"testing"
	"time"
)

func TestPIPGReadbackNegotiationAndAtomicValidation(t *testing.T) {
	p := NewPort()
	in, out := make([]byte, 8), make([]byte, 8)
	in[1] = 1
	put(in, 54, 8, 25)
	if p.Access(PIPG, true, in, out) != 0 || get(out, 54, 8) != 25 || get(out, 22, 8) != 3 || p.IPGBytes() != 12 {
		t.Fatal("write applied before negotiation", out)
	}
	p.NegotiateIPG()
	if p.Access(PIPG, false, in, out) != 0 || get(out, 22, 8) != 25 || get(out, 42, 4) != 3 || get(out, 46, 8) != 255 || get(out, 35, 1) != 0 || p.IPGBytes() != 100 {
		t.Fatal("negotiation/readback", out)
	}
	for _, mutate := range []func([]byte){func(b []byte) { b[1] = 2 }, func(b []byte) { put(b, 18, 2, 1) }, func(b []byte) { put(b, 54, 8, 2) }, func(b []byte) { put(b, 36, 6, 19) }, func(b []byte) { b[0] = 1 }} {
		b := append([]byte(nil), in...)
		mutate(b)
		before := p
		if p.Access(PIPG, true, b, out) == 0 || p != before {
			t.Fatal("invalid request mutated port", b)
		}
	}
	for _, index := range []uint64{0, 1, 2, 4, 18, 20, 21, 24, 32} {
		put(in, 36, 6, index)
		if p.Access(PIPG, false, in, out) != 0 || get(out, 36, 6) != index {
			t.Fatal("capability index", index)
		}
	}
}
func TestPhysicalWireAdmissionAndGap(t *testing.T) {
	var s WireSchedule
	now := time.Unix(1, 0)
	sent := 0
	send := func() bool { sent++; return true }
	if !s.TryTransmit(now, 60, 1_000_000_000, 12, send) || s.Next().Sub(now) != 672*time.Nanosecond {
		t.Fatal("default wire cost")
	}
	if s.TryTransmit(now, 9000, 1_000_000_000, 100, send) || sent != 1 {
		t.Fatal("second flow bypassed physical debt")
	}
	now = s.Next()
	if s.TryTransmit(now, 60, 1_000_000_000, 100, func() bool { return false }) || !s.Ready(now) {
		t.Fatal("backpressure charged debt")
	}
	if !s.TryTransmit(now, 60, 1_000_000_000, 100, send) || s.Next().Sub(now) != 1376*time.Nanosecond {
		t.Fatal("configured gap not charged")
	}
	now = now.Add(time.Hour)
	if !s.TryTransmit(now, 1500, 300_000_000_000, 100, send) || s.Next().Sub(now) != 43*time.Nanosecond {
		t.Fatal("idle burst credit or rounding error")
	}
	for _, n := range []int{0, -1, 1<<20 + 1} {
		if _, err := WireInterval(n, 1_000_000_000, 12); err == nil {
			t.Fatal("invalid frame", n)
		}
	}
	s.Reset()
	if !s.Ready(time.Time{}) {
		t.Fatal("reset retained debt")
	}
}
