// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: MIT
package multiport

import "fmt"

// CheckpointReady permits only transport wiring without retained root authority.
// Transport nonces and buffered packets are reconstructed after restore.
func (w *Wire) CheckpointReady() error {
	if w != nil && (w.rootPending != nil || w.rootReceivedTable != 0) {
		return fmt.Errorf("checkpoint does not support active multiport root bindings")
	}
	return nil
}
