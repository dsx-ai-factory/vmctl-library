// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package mpesw

// Pending is an internal result. A command adapter must retain ownership and
// poll again; it must never expose this value as a firmware status.
const Pending byte = 0xff

// ModeBackend adapts coordinated mode transitions to the command controller.
// One hardware-owned command may poll its operation until acknowledgment.
type ModeBackend struct {
	vport           *ModeBackend
	mode            *Mode
	pending         bool
	enabled, native bool
}

func NewModeBackend(mode *Mode) *ModeBackend { return &ModeBackend{mode: mode} }

// Retain guest command state while the captured sibling proves its new
// transport session. Peer.Send still gates all packets until that completes.
func (b *ModeBackend) Ready() bool {
	return b.mode != nil && (b.mode.peer.Enabled() || b.mode.peer.restoreCheckpoint != nil && b.mode.peer.restoreCheckpoint.Enabled && b.mode.peer.restoreCheckpoint.RemoteEnabled)
}
func (b *ModeBackend) Activate(native bool) byte { return b.transition(true, native) }
func (b *ModeBackend) Deactivate() byte          { return b.transition(false, false) }
func (b *ModeBackend) transition(enabled, native bool) byte {
	if b.mode == nil {
		return 4
	}
	if b.pending && (b.enabled != enabled || b.native != native) {
		return 6
	}
	if !b.pending {
		if !b.mode.Begin(enabled, native) {
			return 4
		}
		b.pending, b.enabled, b.native = true, enabled, native
	}
	done, status := b.mode.Result()
	if !done {
		return Pending
	}
	b.pending = false
	return status
}
func (b *ModeBackend) Reset() {
	b.pending = false
	if b.vport != nil {
		b.vport.pending = false
	}
	if b.mode != nil {
		b.mode.Cancel()
	}
}

// Active also retains the controller state while a teardown is awaiting ACK.
func (b *ModeBackend) Active() bool { return b.mode != nil && (b.pending || b.mode.Active()) }

func NewSharedBackend(mode, vport *Mode) *ModeBackend {
	b := NewModeBackend(mode)
	b.vport = NewModeBackend(vport)
	return b
}
func (b *ModeBackend) ActivateVport() byte {
	if b.vport == nil {
		return 2
	}
	return b.vport.transition(true, false)
}
func (b *ModeBackend) DeactivateVport() byte {
	if b.vport == nil {
		return 2
	}
	return b.vport.transition(false, false)
}
func (b *ModeBackend) VportActive() bool { return b.vport != nil && b.vport.Active() }
