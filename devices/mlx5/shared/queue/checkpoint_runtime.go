// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package queue

import (
	"fmt"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dma"
)

// BindCheckpointRuntime replaces only process-local callbacks. Saved progress,
// payloads, rings and committed-delivery flags retain their original identity.
// The owning adapter validates queue configuration before constructing fresh.
func (q *SendQueue) BindCheckpointRuntime(fresh *SendQueue) {
	q.ReadKey = fresh.ReadKey
	q.Deliver = fresh.Deliver
	q.Complete = fresh.Complete
}
func (q *ReceiveQueue) BindCheckpointRuntime(fresh *ReceiveQueue) {
	q.CheckKey = fresh.CheckKey
	q.WriteKey = fresh.WriteKey
	q.Complete = fresh.Complete
}
func (q *CopyQueue) BindCheckpointRuntime(fresh *CopyQueue) {
	q.Copy = fresh.Copy
	q.Update = fresh.Update
	q.RDMA = fresh.RDMA
	q.Complete = fresh.Complete
}

func checkpointRing(r dma.Ring, send bool) error {
	if r.PageShift > 30 || r.LogSize > 15 || r.LogStride > 8 || len(r.Pages) > 1<<16 || send && r.LogStride != 6 || !send && r.LogStride < 4 {
		return fmt.Errorf("invalid local queue ring geometry")
	}
	return nil
}
func (q *SendQueue) CheckpointReady() error {
	if q == nil {
		return nil
	}
	if q.QPN == 0 || q.QPN > 0xffffff {
		return ErrSend
	}
	if err := checkpointRing(q.Ring, true); err != nil {
		return err
	}
	if p := q.pending; p != nil && (p.counter != q.consumer || p.blocks == 0 || p.blocks > 1<<q.Ring.LogSize || len(p.payload) > 1<<20) {
		return fmt.Errorf("invalid local SEND progress")
	}
	return nil
}
func (q *ReceiveQueue) CheckpointReady() error {
	if q == nil {
		return nil
	}
	if err := checkpointRing(q.Ring, false); err != nil {
		return err
	}
	if p := q.pending; p != nil {
		if len(p.payload) > 1<<20 || len(p.segments) > 16 || p.next < 0 || p.next > len(p.segments) {
			return fmt.Errorf("invalid local receive progress")
		}
		last := 0
		for _, s := range p.segments {
			if s.start != last || s.end < s.start || s.end > len(p.payload) || uint64(s.end-s.start) > ^uint64(0)-s.address {
				return fmt.Errorf("invalid local receive segment")
			}
			last = s.end
		}
		if last != len(p.payload) {
			return fmt.Errorf("incomplete local receive segments")
		}
	}
	return nil
}
func (q *CopyQueue) CheckpointReady() error {
	if q == nil {
		return nil
	}
	if q.QPN == 0 || q.QPN > 0xffffff {
		return ErrSend
	}
	if q.pendingBlocks > 1<<q.Ring.LogSize || q.pendingOpcode != 0 && q.pendingOpcode != 0x32 && q.pendingOpcode != 0x25 && q.pendingOpcode != 0x08 && q.pendingOpcode != 0x10 {
		return fmt.Errorf("invalid local copy queue progress")
	}
	return checkpointRing(q.Ring, true)
}
