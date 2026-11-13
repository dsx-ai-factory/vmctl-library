// SPDX-License-Identifier: Apache-2.0
package model

import (
	"bytes"
	"github.com/nvidia-dev/vmctl/devices/mlx5/shared/limits"
	"github.com/nvidia-dev/vmctl/devices/mlx5/shared/statistics"
	"github.com/nvidia-dev/vmctl/pkg/device"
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
		switch transmitResult(m.managedUplink, frame) {
		case device.SendQueued:
			return
		case device.SendFull:
			// Retain serialization debt, not downstream congestion. Existing
			// Ethernet transport-full behavior remains a counted drop.
			if !m.managedWireSerializationBusy() {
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
		result := transmitResult(m.managedUplink, q.frames[q.head])
		if result == device.SendFull && m.managedWireSerializationBusy() {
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

func (m *Model) managedWireSerializationBusy() bool {
	link, ok := m.managedUplink.(*physicalLink)
	return ok && !m.wireSchedule.Ready(link.now())
}
