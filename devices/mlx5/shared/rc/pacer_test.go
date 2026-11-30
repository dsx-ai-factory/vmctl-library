// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package rc

import (
	"math/big"
	"testing"
	"time"
)

func TestPacerRatesAndBackpressure(t *testing.T) {
	p, err := NewPacer(300_000_000_000)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(100, 0)
	frame := make([]byte, 1500)
	calls := 0
	send := func(b []byte) bool { calls++; return true }
	if !p.TryTransmit(now, frame, send) || p.Next() != now.Add(40*time.Nanosecond) {
		t.Fatal("line rate", p.Next())
	}
	if p.TryTransmit(now.Add(39*time.Nanosecond), frame, send) || calls != 1 {
		t.Fatal("exceeded rate")
	}
	if err := p.SetReciprocal(8192); err != nil {
		t.Fatal(err)
	}
	if p.Next() != now.Add(40*time.Nanosecond) {
		t.Fatal("update erased committed debt")
	}
	next := p.Next()
	if p.TryTransmit(next, frame, func([]byte) bool { return false }) || p.Next() != next {
		t.Fatal("backpressure charged")
	}
	if !p.TryTransmit(next, frame, send) || p.Next() != next.Add(80*time.Nanosecond) {
		t.Fatal("half rate not applied")
	}
	if err := p.SetReciprocal(2048); err != nil {
		t.Fatal(err)
	}
	if dt, err := p.Interval(1500); err != nil || dt != 40*time.Nanosecond {
		t.Fatal("line cap", dt, err)
	}
	idle := now.Add(time.Second)
	if !p.TryTransmit(idle, frame, send) || p.TryTransmit(idle, frame, send) {
		t.Fatal("idle burst credit")
	}
	if err := p.SetReciprocal(0); err != ErrPacingRate {
		t.Fatal(err)
	}
	if dt, _ := p.Interval(1500); dt != 40*time.Nanosecond {
		t.Fatal("failed update changed rate")
	}
}

func TestPacerWideArithmetic(t *testing.T) {
	for _, bps := range []uint64{1, 1_000_000, 300_000_000_000, 1_000_000_000_000} {
		for _, rate := range []uint32{4096, 8192, 0xffffffff} {
			for _, length := range []int{1, 1500, 65536, 1 << 20} {
				p, _ := NewPacer(bps)
				if err := p.SetReciprocal(rate); err != nil {
					t.Fatal(err)
				}
				numerator := new(big.Int).SetUint64(uint64(length) * 8 * 1_000_000_000)
				numerator.Mul(numerator, new(big.Int).SetUint64(uint64(rate)))
				denominator := new(big.Int).SetUint64(bps * 4096)
				numerator.Add(numerator, new(big.Int).Sub(denominator, big.NewInt(1)))
				want := numerator.Quo(numerator, denominator)
				dt, err := p.Interval(length)
				if !want.IsInt64() {
					if err != ErrPacingRate {
						t.Fatal("overflow", dt, err)
					}
					continue
				}
				if err != nil || int64(dt) != want.Int64() {
					t.Fatal(bps, rate, length, dt, want, err)
				}
			}
		}
	}
	for _, bps := range []uint64{0, 1_000_000_000_001} {
		if _, err := NewPacer(bps); err != ErrPacingRate {
			t.Fatal(bps, err)
		}
	}
}
