// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package functionpeer

import (
	"fmt"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/mpesw"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/multiport"
	"github.com/NVIDIA/vmctl/pkg/device"
)

var _ [device.MaxMessageSize - mpesw.MaxMessageSize]byte

// EnableMultiportChannel binds a BF4 manager to its unique sibling manager.
// It provides transport only; it does not advertise shared-FDB capabilities,
// activate a LAG, or grant host/VF attachments access to the sibling's resources.
func (e *Endpoint) EnableMultiportChannel(deliver func(mpesw.Packet)) error {
	if e.multiport != [4]*multiport.Wire{} || !e.manager || e.connectX9 || e.plane > 1 || e.coordinatedPeer != nil {
		return fmt.Errorf("multiport channel requires an unconfigured BF4 manager")
	}
	peer, err := mpesw.NewPeer(deliver)
	if err != nil {
		return err
	}
	e.coordinatedPeer = peer
	return nil
}
func (e *Endpoint) coordinatedMembership() {
	if e.coordinatedPeer == nil {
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
	e.coordinatedPeer.Connect(id)
}
func (e *Endpoint) pollCoordinated() {
	if e.coordinatedPeer != nil {
		e.coordinatedPeer.Poll(func(id string, b []byte) bool {
			return e.peers.TrySend(device.PeerID(id), b) == device.SendQueued
		})
	}
}
func (e *Endpoint) MultiportReady() bool {
	return e.coordinatedPeer != nil && e.coordinatedPeer.Ready()
}
func (e *Endpoint) SetMultiportEnabled(enabled bool) {
	if e.coordinatedPeer != nil && e.coordinatedPeer.SetEnabled(enabled) {
		e.notify()
	}
}
func (e *Endpoint) SendMultiport(packet mpesw.Packet) bool {
	return e.coordinatedPeer != nil && e.coordinatedPeer.Send(packet, func(id string, b []byte) bool {
		return e.peers.TrySend(device.PeerID(id), b) == device.SendQueued
	})
}

func (e *Endpoint) MultiportSession() (uint64, uint64) {
	if e.coordinatedPeer == nil {
		return 0, 0
	}
	return e.coordinatedPeer.Session()
}

// PublishMultiportTargets accepts an owner-built detached inventory.
func (e *Endpoint) PublishMultiportTargets(targets []mpesw.Target) bool {
	if e.coordinatedPeer == nil {
		return false
	}
	pending := e.coordinatedPeer.TargetsPending()
	ok := e.coordinatedPeer.SetTargets(targets)
	if ok && !pending && e.coordinatedPeer.TargetsPending() {
		e.notify()
	}
	return ok
}
func (e *Endpoint) MultiportTarget(deliver bool, id uint32) uint64 {
	if e.coordinatedPeer == nil {
		return 0
	}
	return e.coordinatedPeer.Target(deliver, id)
}

// ConfigureMultiportMode binds lifecycle callbacks to this native attachment's
// fixed PF role. Hosts and PF1 cannot acquire PF0's command issuer role.
func (e *Endpoint) ConfigureMultiportMode(activate func(bool) byte, revoke func()) (*mpesw.Mode, error) {
	if e.coordinatedPeer == nil || !e.manager || e.connectX9 || e.plane > 1 {
		return nil, fmt.Errorf("multiport mode requires a configured BF4 manager channel")
	}
	return e.coordinatedPeer.ConfigureMode(e.plane == 0, activate, revoke)
}

func (e *Endpoint) ConfigureMultiportVportMode(activate func(uint64) byte, revoke func()) (*mpesw.Mode, error) {
	if e.coordinatedPeer == nil || !e.manager || e.connectX9 || e.plane > 1 {
		return nil, fmt.Errorf("vport mode requires a BF4 manager channel")
	}
	return e.coordinatedPeer.ConfigureVportMode(e.plane == 0, activate, revoke)
}
