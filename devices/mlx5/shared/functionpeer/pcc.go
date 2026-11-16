// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package functionpeer

import (
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/pcccontrol"
	"github.com/NVIDIA/vmctl/pkg/device"
)

// Each sibling has its own authenticated session and in-flight request.
// Plane zero owns the board; other planes cannot access each other's sessions.
func (e *Endpoint) EnablePCC(handler func(bool, []byte) byte) {
	if !e.manager {
		return
	}
	if e.plane != 0 {
		e.pcc[0] = pcccontrol.New(false, handler)
		return
	}
	limit := 2
	if e.connectX9 {
		limit = 4
	}
	for i := 1; i < limit; i++ {
		e.pcc[i] = pcccontrol.New(true, handler)
	}
}
func (e *Endpoint) pccMembership() {
	for plane, endpoint := range e.pcc {
		if endpoint == nil {
			continue
		}
		role := e.peerPort(false, uint8(plane))
		id := ""
		count := 0
		for _, p := range e.members {
			if p.Port == role {
				count++
				if p.Connected {
					id = string(p.ID)
				}
			}
		}
		if count != 1 {
			id = ""
		}
		endpoint.Connect(id)
	}
}
func (e *Endpoint) receivePCC(from string, packet []byte) bool {
	handled := false
	for _, endpoint := range e.pcc {
		if endpoint != nil && endpoint.Receive(from, packet) {
			handled = true
		}
	}
	return handled
}
func (e *Endpoint) pollPCC() {
	for _, endpoint := range e.pcc {
		if endpoint != nil {
			endpoint.Poll(func(id string, p []byte) bool {
				return e.peers.TrySend(device.PeerID(id), p) == device.SendQueued
			})
		}
	}
}
func (e *Endpoint) AccessPCC(write bool, payload []byte) byte {
	if e.pcc[0] == nil || !e.manager || e.plane == 0 {
		return 8
	}
	status := e.pcc[0].Exchange(write, payload)
	if status == pcccontrol.Pending {
		e.notify()
	}
	return status
}
