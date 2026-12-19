// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/limits"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/statistics"
	"github.com/NVIDIA/vmctl/pkg/device"
)

// managedWireQueue is a bounded emulator egress queue, not a hardware buffer-size
// claim. A serialized port can be busy while the switch admits another frame.
// Only the already-steered frame is retained; forwarding actions execute once.
type managedWireQueue struct {
	frames      [limits.SoftwareQueueDepth][]byte
	head, count int
}

func (m *Model) discardManagedWireQueue() {
	if q := m.managedWireQueue; q != nil {
		m.stats.Add(statistics.DiscardDrops, uint64(q.count))
		m.managedWireQueue = nil
	}
}

func (m *Model) transmitManagedWire(frame []byte) {
	m.flushManagedWireQueue()
	q := m.managedWireQueue
	if q == nil || q.count == 0 {
		result, busy := m.transmitManagedFrame(frame)
		switch result {
		case device.SendQueued:
			return
		case device.SendFull:
			// Retain serialization debt, not downstream congestion. Existing
			// Ethernet transport-full behavior remains a counted drop.
			if !busy {
				m.stats.Add(statistics.SwitchUnavailable, 1)
				return
			}
		default:
			m.stats.Add(statistics.SwitchUnavailable, 1)
			return
		}
	}
	if q == nil {
		q = &managedWireQueue{}
		m.managedWireQueue = q
	}
	if q.count == len(q.frames) {
		m.stats.Add(statistics.SwitchUnavailable, 1)
		return
	}
	q.frames[(q.head+q.count)%len(q.frames)] = bytes.Clone(frame)
	q.count++
}

func (m *Model) flushManagedWireQueue() {
	q := m.managedWireQueue
	if q == nil || q.count == 0 {
		return
	}
	if m.managedUplink == nil || !m.uplinkAvailable() {
		m.discardManagedWireQueue()
		return
	}
	for budget := 0; budget < 256 && q.count > 0; budget++ {
		result, busy := m.transmitManagedFrame(q.frames[q.head])
		if result == device.SendFull && busy {
			return
		}
		if result != device.SendQueued {
			m.stats.Add(statistics.SwitchUnavailable, 1)
		}
		q.frames[q.head] = nil
		q.head = (q.head + 1) % len(q.frames)
		q.count--
	}
	if q.count > 0 && m.notifier != nil {
		m.notifier.Notify()
	}
}

func (m *Model) transmitManagedFrame(frame []byte) (device.SendResult, bool) {
	if link, ok := m.managedUplink.(*physicalLink); ok {
		return link.transmit(frame)
	}
	return transmitResult(m.managedUplink, frame), false
}
