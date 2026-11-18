// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: MIT
package mpesw

import "fmt"

// CheckpointReady permits only inactive controllers until coordinated peer
// restore can preserve active LAG relationships.
func (c *Controller) CheckpointReady() error {
	if c != nil && (c.active || c.nativeFDB || c.vportActive) {
		return fmt.Errorf("checkpoint does not support active multiport configurations")
	}
	return nil
}

// CheckpointReady rejects active or unfinished coordinated mode transitions.
// An idle sibling transport may reconnect without saving its session state.
func (p *Peer) CheckpointReady() error {
	if p == nil {
		return nil
	}
	if p.enabled || p.remoteEnabled {
		return fmt.Errorf("checkpoint does not support active multiport peer modes")
	}
	for _, m := range []*Mode{p.mode, p.vportMode} {
		if m != nil && (m.active || m.waiting) {
			return fmt.Errorf("checkpoint does not support active multiport peer modes")
		}
	}
	return nil
}
