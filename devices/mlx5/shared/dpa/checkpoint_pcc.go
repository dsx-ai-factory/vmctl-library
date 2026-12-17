// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import (
	"fmt"
	"time"
)

func (p *PCCProbes) CheckpointReady(owner uint16, id Handle) error {
	if p == nil || p.owner != owner || p.process != id || p.limit < 1 || p.limit > 256 || p.timeout <= 0 || p.timeout > time.Second || len(p.pending) > p.limit || len(p.pending) != len(p.flows) || !p.closed && (p.pending == nil || p.flows == nil) {
		return fmt.Errorf("invalid PCC probe configuration")
	}
	for key, v := range p.pending {
		if key.Owner != owner || key.Process != id || key.Sequence == 0 || key.Sequence > p.next || v.flow == 0 || p.flows[v.flow] != key || v.queued.IsZero() {
			return fmt.Errorf("invalid PCC probe ownership")
		}
	}
	return nil
}
func (e *PCCEvents) CheckpointReady(owner uint16, id Handle) error {
	if e == nil || e.owner != owner || e.process != id || e.limit < 1 || e.limit > 65536 || len(e.pending) > e.limit || !e.closed && e.pending == nil {
		return fmt.Errorf("invalid PCC event configuration")
	}
	for _, flow := range e.pending {
		if flow == 0 {
			return fmt.Errorf("invalid PCC event flow")
		}
	}
	return nil
}
func (f *PCCFlowTags) CheckpointReady() error {
	if f == nil || len(f.live) < 1 || len(f.live) > 8191 || len(f.live) != len(f.generations) {
		return fmt.Errorf("invalid PCC flow-tag configuration")
	}
	for i, g := range f.generations {
		if g >= 1<<19 || f.live[i] && g == 0 {
			return fmt.Errorf("invalid PCC flow-tag generation")
		}
	}
	return nil
}
