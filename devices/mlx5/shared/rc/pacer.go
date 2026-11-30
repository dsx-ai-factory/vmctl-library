// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package rc

import (
	"errors"
	"math/bits"
	"time"
)

var ErrPacingRate = errors.New("invalid PCC pacing rate")

// Pacer serializes a flow's packet admission using caller-supplied monotonic
// time. This is a software scheduling policy, not a hardware timing model.
// A DOCA rate r is a fraction of line rate scaled by 2^20. The public CX9
// handler emits its reciprocal 2^32/r, so serialization time scales by
// reciprocal/4096. Values faster than line rate are capped at line rate.
// The owner must serialize access and discard the object when its flow dies.
type Pacer struct {
	lineBPS    uint64
	reciprocal uint32
	next       time.Time
}

func NewPacer(lineBitsPerSecond uint64) (*Pacer, error) {
	if lineBitsPerSecond == 0 || lineBitsPerSecond > 1_000_000_000_000 {
		return nil, ErrPacingRate
	}
	return &Pacer{lineBPS: lineBitsPerSecond, reciprocal: 4096}, nil
}

// SetReciprocal changes spacing charged by subsequent accepted packets.
// Already committed serialization debt is preserved across rate changes.
func (p *Pacer) SetReciprocal(rate uint32) error {
	if p == nil || p.lineBPS == 0 || rate == 0 {
		return ErrPacingRate
	}
	if rate < 4096 {
		rate = 4096
	}
	p.reciprocal = rate
	return nil
}

// Interval rounds up to nanoseconds, preventing truncation from exceeding the
// requested rate. Bounded frame length and 128-bit multiplication avoid overflow
// even at the slowest representable reciprocal. Ethernet overhead is included
// only when present in the frame length supplied by the transport.
func (p *Pacer) Interval(frameBytes int) (time.Duration, error) {
	if p == nil || p.lineBPS == 0 || frameBytes <= 0 || frameBytes > 1<<20 {
		return 0, ErrPacingRate
	}
	hi, lo := bits.Mul64(uint64(frameBytes)*8*1_000_000_000, uint64(p.reciprocal))
	denominator := p.lineBPS * 4096
	if hi >= denominator {
		return 0, ErrPacingRate
	}
	ns, rem := bits.Div64(hi, lo, denominator)
	if rem != 0 {
		ns++
	}
	if ns > uint64(1<<63-1) {
		return 0, ErrPacingRate
	}
	return time.Duration(ns), nil
}

func (p *Pacer) Ready(now time.Time) bool { return p != nil && p.lineBPS != 0 && !now.Before(p.next) }
func (p *Pacer) Next() time.Time {
	if p == nil {
		return time.Time{}
	}
	return p.next
}

// TryTransmit charges only after the transport accepts the exact packet. Idle
// periods do not accumulate burst credit. The callback must not reenter Pacer.
func (p *Pacer) TryTransmit(now time.Time, frame []byte, transmit func([]byte) bool) bool {
	if !p.Ready(now) || transmit == nil {
		return false
	}
	interval, err := p.Interval(len(frame))
	if err != nil {
		return false
	}
	if !transmit(frame) {
		return false
	}
	p.next = now.Add(interval)
	return true
}
