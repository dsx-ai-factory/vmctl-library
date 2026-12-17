// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/pcc"
	"time"
)

func configurationnicObject(v nicObject) nicObject {
	// A nonnil empty TX batch retires the already accepted WQE without sending
	// its old frames again. Queue geometry, consumer and completion ownership stay.
	if v.pending != nil {
		v.pending = make([][]byte, 0)
	}
	v.pendingTX = nil
	v.sent = 0
	v.hairpinPackets = nil
	v.hairpinBytes = 0
	v.txFrame = nil
	v.txFrames = nil
	v.txSegments = nil
	return v
}
func configurationrdmaSend(v rdmaSend) rdmaSend {
	v.frames = nil
	v.index = 0
	v.sent = 0
	v.retryNext = 0
	v.retryEnd = 0
	// Keep only the CQ retirement record. Unacknowledged reliable sends complete
	// with transport-retry-exceeded instead of replaying bytes to a stale peer.
	if !v.acknowledged && v.failure == 0 {
		v.failure = 0x15
	}
	return v
}
func configurationrdmaQP(v rdmaQP) rdmaQP {
	v.receive = rdmaReceive{}
	v.retryPending = false
	v.last = time.Time{}
	v.retries = 0
	return v
}
func configurationpccTXRoute(v pccTXRoute) pccTXRoute { v.pending = nil; return v }
func configurationWireQueue(g *checkpointEncoder, v *managedWireQueue) *managedWireQueue {
	if g.configurationOnly {
		return nil
	}
	return v
}
func checkpointResponder(g *checkpointEncoder, v *pcc.Responder) (*pcc.ResponderCheckpoint, error) {
	s, err := v.Checkpoint(g.now)
	if err != nil {
		return nil, err
	}
	if g.configurationOnly && s != nil {
		s.Queue = nil
	}
	return s, nil
}
