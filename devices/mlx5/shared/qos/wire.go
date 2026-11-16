// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package qos

import (
	"errors"
	"time"
)

var ErrWireRate = errors.New("invalid physical port serialization parameters")

// WireSchedule accounts for one aggregate physical egress port. Time and actual
// transport acceptance are supplied by its serialized frontend, never by DMA.
// It models serialization/admission, not PHY signal timing or host throughput.
type WireSchedule struct{ next time.Time }

func (s *WireSchedule) Next() time.Time          { return s.next }
func (s *WireSchedule) Ready(now time.Time) bool { return !now.Before(s.next) }
func (s *WireSchedule) Reset()                   { s.next = time.Time{} }

func WireInterval(frameBytes int, lineBPS uint64, gapBytes uint32) (time.Duration, error) {
	if frameBytes <= 0 || frameBytes > 1<<20 || lineBPS < 100_000_000 || lineBPS > 1_000_000_000_000 || gapBytes < 12 || gapBytes > 1020 || gapBytes%4 != 0 {
		return 0, ErrWireRate
	}
	// Managed Ethernet frames exclude FCS and preamble/SFD. Pad to the minimum
	// Ethernet frame, then charge the actual operational inter-packet gap.
	octets := uint64(max(frameBytes, 60)) + 4 + 8 + uint64(gapBytes)
	numerator := octets * 8 * 1_000_000_000
	return time.Duration((numerator + lineBPS - 1) / lineBPS), nil
}

// TryTransmit charges debt only for an accepted frame and never banks idle time.
func (s *WireSchedule) TryTransmit(now time.Time, frameBytes int, lineBPS uint64, gapBytes uint32, send func() bool) bool {
	if !s.Ready(now) || send == nil {
		return false
	}
	interval, err := WireInterval(frameBytes, lineBPS, gapBytes)
	if err != nil || !send() {
		return false
	}
	s.next = now.Add(interval)
	return true
}
