// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: Apache-2.0
package functionpeer

import (
	"fmt"
	"github.com/nvidia-dev/vmctl/devices/mlx5/shared/mpesw"
	"github.com/nvidia-dev/vmctl/pkg/device"
)

var _ [device.MaxMessageSize - mpesw.MaxMessageSize]byte

// EnableMultiportChannel binds a BF4 manager to its unique sibling manager.
// It provides transport only; it does not advertise shared-FDB capabilities,
// activate a LAG, or grant host/VF attachments access to the sibling's resources.
func (e *Endpoint) EnableMultiportChannel(deliver func(mpesw.Packet)) error {
	if !e.manager || e.connectX9 || e.plane > 1 || e.multiport != nil {
		return fmt.Errorf("multiport channel requires an unconfigured BF4 manager")
	}
	peer, err := mpesw.NewPeer(deliver)
	if err != nil {
		return err
	}
	e.multiport = peer
	return nil
}
func (e *Endpoint) multiportMembership() {
	if e.multiport == nil {
		return
	}
	role := e.peerPort(false, 1-e.plane)
	id := ""
	count := 0
	for _, p := range e.members {
		if p.Port != role {
			continue
		}
		count++
		if p.Connected {
			id = string(p.ID)
		}
	}
	if count != 1 {
		id = ""
	}
	e.multiport.Connect(id)
}
func (e *Endpoint) pollMultiport() {
	if e.multiport != nil {
		e.multiport.Poll(func(id string, b []byte) bool {
			return e.peers.TrySend(device.PeerID(id), b) == device.SendQueued
		})
	}
}
func (e *Endpoint) MultiportReady() bool { return e.multiport != nil && e.multiport.Ready() }
func (e *Endpoint) SetMultiportEnabled(enabled bool) {
	if e.multiport != nil && e.multiport.SetEnabled(enabled) {
		e.notify()
	}
}
func (e *Endpoint) SendMultiport(packet mpesw.Packet) bool {
	return e.multiport != nil && e.multiport.Send(packet, func(id string, b []byte) bool {
		return e.peers.TrySend(device.PeerID(id), b) == device.SendQueued
	})
}

func (e *Endpoint) MultiportSession() (uint64, uint64) {
	if e.multiport == nil {
		return 0, 0
	}
	return e.multiport.Session()
}

// PublishMultiportTargets accepts an owner-built detached inventory.
func (e *Endpoint) PublishMultiportTargets(targets []mpesw.Target) bool {
	if e.multiport == nil {
		return false
	}
	pending := e.multiport.TargetsPending()
	ok := e.multiport.SetTargets(targets)
	if ok && !pending && e.multiport.TargetsPending() {
		e.notify()
	}
	return ok
}
func (e *Endpoint) MultiportTarget(deliver bool, id uint32) uint64 {
	if e.multiport == nil {
		return 0
	}
	return e.multiport.Target(deliver, id)
}

// ConfigureMultiportMode binds lifecycle callbacks to this native attachment's
// fixed PF role. Hosts and PF1 cannot acquire PF0's command issuer role.
func (e *Endpoint) ConfigureMultiportMode(activate func(bool) byte, revoke func()) (*mpesw.Mode, error) {
	if e.multiport == nil || !e.manager || e.connectX9 || e.plane > 1 {
		return nil, fmt.Errorf("multiport mode requires a configured BF4 manager channel")
	}
	return e.multiport.ConfigureMode(e.plane == 0, activate, revoke)
}

func (e *Endpoint) ConfigureMultiportVportMode(activate func(uint64) byte, revoke func()) (*mpesw.Mode, error) {
	if e.multiport == nil || !e.manager || e.connectX9 || e.plane > 1 {
		return nil, fmt.Errorf("vport mode requires a BF4 manager channel")
	}
	return e.multiport.ConfigureVportMode(e.plane == 0, activate, revoke)
}
