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
