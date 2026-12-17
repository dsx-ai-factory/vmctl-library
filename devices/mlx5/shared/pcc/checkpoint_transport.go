// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package pcc

import (
	"fmt"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
)

func (t *Transport) CheckpointReady(tracker *dpa.PCCProbes) error {
	if t == nil || t.tracker == nil || t.tracker != tracker || len(t.requests) != tracker.Pending() {
		return fmt.Errorf("invalid PCC transport graph")
	}
	for id, r := range t.requests {
		actual, err := Identity(r.packet)
		if err != nil || actual != id || !tracker.Contains(id) || r.flow == 0 || len(r.frame) > 8192 {
			return fmt.Errorf("invalid PCC request identity")
		}
	}
	return nil
}
