// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"fmt"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/rc"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/roce"
	"time"
)

func (m *Model) checkpointRDMAReady() error {
	for id, q := range m.rdmaQPs {
		if q == nil {
			return fmt.Errorf("nil RDMA queue %d", id)
		}
		if err := m.validateCheckpointLocalQP(id, q); err != nil {
			return err
		}
	}
	return nil
}

func (m *Model) validateCheckpointRDMA() error {
	if err := m.checkpointRDMAReady(); err != nil {
		return err
	}
	if limit := m.resourceLimit("max_qp", 64); len(m.rdmaQPs) > int(limit) {
		return fmt.Errorf("RDMA checkpoint exceeds %d queues", limit)
	}
	sends := map[*rdmaSend]bool{}
	for id, q := range m.rdmaQPs {
		if id == 0 || id > rc.Mask || q.state > 6 || q.retries < 0 || q.window.Next > rc.Mask || q.receive.remaining > maxRDMAWrite || q.receive.address > ^uint64(0)-uint64(q.receive.remaining) {
			return fmt.Errorf("invalid RDMA queue %d context", id)
		}
		if err := checkpointRDMARing(q.ring); err != nil {
			return fmt.Errorf("RDMA queue %d: %w", id, err)
		}
		if q.ud != nil {
			if q.ud.owner == 0 || !m.userContexts[q.ud.owner] || qpGet(q.context[:], 8, 8) != 2 {
				return fmt.Errorf("invalid UD queue %d ownership or transport", id)
			}
			if err := checkpointRDMARing(q.ud.receive); err != nil {
				return fmt.Errorf("UD queue %d receive: %w", id, err)
			}
		}
		for count, s := 0, q.send; s != nil; count, s = count+1, s.next {
			if sends[s] || count >= 8 {
				return fmt.Errorf("RDMA queue %d has cyclic, shared or oversized send chain", id)
			}
			sends[s] = true
			if q.ud != nil && s.failure == 0 && ((!s.acknowledged && len(s.frames) != 1) || (s.acknowledged && len(s.frames) > 1)) {
				return fmt.Errorf("invalid UD queue %d datagram", id)
			}
			if s.blocks == 0 || s.blocks > 1<<15 || len(s.frames) > maxRDMAWrite/256+1 || s.psn > rc.Mask || s.index < 0 || s.sent < s.index || s.sent > len(s.frames) || s.retryNext < 0 || s.retryEnd < s.retryNext || s.retryEnd > s.sent {
				return fmt.Errorf("invalid RDMA queue %d send progress", id)
			}
			size := 0
			for _, frame := range s.frames {
				size += len(frame)
				if len(frame) > 8192 {
					return fmt.Errorf("oversized RDMA queue %d frame", id)
				}
			}
			if size > 2*maxRDMAWrite {
				return fmt.Errorf("oversized RDMA queue %d send payload", id)
			}
		}
		window := q.window.Checkpoint()
		for psn, p := range window.Pending {
			if psn != p.PSN || p.QPN != id || len(p.Payload) > 4096 {
				return fmt.Errorf("invalid RDMA queue %d buffered packet identity", id)
			}
			if _, err := roce.Encode(p); err != nil {
				return fmt.Errorf("invalid RDMA queue %d buffered packet: %w", id, err)
			}
		}
	}
	return nil
}
func checkpointRDMARing(r dmaRing) error {
	if r.PageShift > 30 || r.LogSize > 15 || r.LogStride > 8 || len(r.Pages) > 1<<16 {
		return fmt.Errorf("invalid RDMA ring geometry")
	}
	return nil
}

// Both the source and a restored model remain frozen until Resume. Move only
// host-clock scheduling origins; guest counters and wire PSNs stay exact.
func (m *Model) freezeCheckpointClock(now time.Time) {
	if m.checkpointFrozenAt.IsZero() {
		m.checkpointFrozenAt = now
	}
	for i := range m.sfs {
		if child := m.sfs[i].model; child != nil {
			child.freezeCheckpointClock(now)
		}
	}
}
func (m *Model) resumeCheckpointClock(now time.Time) {
	if !m.checkpointFrozenAt.IsZero() {
		for _, q := range m.rdmaQPs {
			if !q.last.IsZero() {
				q.last = now.Add(q.last.Sub(m.checkpointFrozenAt))
			}
			q.adaptive.Rebase(m.checkpointFrozenAt, now)
			q.pacer.Rebase(m.checkpointFrozenAt, now)
		}
		if !m.started.IsZero() {
			m.started = now.Add(m.started.Sub(m.checkpointFrozenAt))
		}
		seenProbes := map[*dpa.PCCProbes]bool{}
		for _, outbox := range m.dpaOutboxes {
			if b := outbox.pcc; b != nil && b.probes != nil && !seenProbes[b.probes] {
				b.probes.RebaseCheckpointClock(m.checkpointFrozenAt, now)
				seenProbes[b.probes] = true
			}
		}
		m.pccResponder.RebaseCheckpointClock(m.checkpointFrozenAt, now)
		m.checkpointFrozenAt = time.Time{}
	}
	for i := range m.sfs {
		if child := m.sfs[i].model; child != nil {
			child.resumeCheckpointClock(now)
		}
	}
}

// BeginCheckpointFreeze records the point at which the native frontend gates
// callbacks, including attempts rejected by a later component preflight. The
// frontend must call Resume to reopen a gate after either success or failure.
func (m *Model) BeginCheckpointFreeze() { m.freezeCheckpointClock(time.Now()) }

// Normalize against the frozen monotonic origin before JSON drops monotonic
// metadata. This retains elapsed time even if wall time changed before freeze.
func checkpointTimestamp(t, origin time.Time) time.Time {
	if t.IsZero() {
		return t
	}
	return origin.Add(t.Sub(origin))
}
