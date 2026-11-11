// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package command

// Pending retains a command's private snapshots until a peer operation finishes.
// Poll and Finish run only on the owning device event loop. No guest input is
// reread while ownership belongs to the device.
type Pending struct {
	Poll   func([]byte) bool
	finish func() error
	output []byte
}

func (*Pending) Error() string { return "command awaiting sibling acknowledgment" }
func (p *Pending) Resume() (bool, error) {
	if !p.Poll(p.output) {
		return false, nil
	}
	return true, p.finish()
}
