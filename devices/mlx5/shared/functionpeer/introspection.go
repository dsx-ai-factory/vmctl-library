// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package functionpeer

import (
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/introspection"
	"github.com/NVIDIA/vmctl/pkg/device"
)

func (e *Endpoint) EnableIntrospection(read func(uint64, []byte) error) {
	if !e.connectX9 {
		e.introspection = &introspection.Channel{Manager: e.manager, ReadMemory: read}
	}
}
func (e *Endpoint) bindIntrospection() {
	if e.introspection == nil {
		return
	}
	nonce := uint64(0)
	if e.connected && !e.checkpointPending {
		if e.manager && e.gate {
			nonce = e.request
		}
		if !e.manager && e.host.Enabled() {
			nonce = e.nonce
		}
	}
	e.introspection.Bind(nonce)
}
func (e *Endpoint) IntrospectionReady() bool {
	e.bindIntrospection()
	return e.introspection != nil && e.introspection.Ready()
}
func (e *Endpoint) ReadIntrospection(address uint64, data []byte) error {
	if !e.IntrospectionReady() {
		return introspection.ErrUnavailable
	}
	err := e.introspection.Read(address, data)
	e.notify()
	return err
}
func (e *Endpoint) CancelIntrospection() {
	if e.introspection != nil {
		e.introspection.CancelRead()
	}
}
func (e *Endpoint) pollIntrospection() {
	e.bindIntrospection()
	if e.introspection != nil {
		e.introspection.Poll(func(b []byte) bool { return e.peers.TrySend(e.peer, b) == device.SendQueued })
	}
}
