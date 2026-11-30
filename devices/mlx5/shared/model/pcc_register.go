// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
	"slices"
)

func (m *Model) pccRegister(id uint16, in, out []byte) bool {
	return m.pccRegisterPort(id, in, out, 0)
}

func (m *Model) pccRegisterPort(id uint16, in, out []byte, port uint8) bool {
	if id != dpa.PPCCRegister {
		return false
	}
	fail := func(status byte) bool { m.resourceFailure(out, status); return true }
	if !m.initialized || !m.embedded || !m.eswitchManager || m.parent != nil || m.sf != nil || len(in) != 16+dpa.PPCCRegisterSize || len(out) != len(in) || binary.BigEndian.Uint16(in[2:]) != 0 {
		return fail(3)
	}
	var config *pccConfigResource
	for _, candidate := range m.pccConfigs {
		if m.pccConfigOperational(candidate) && candidate.resources.host.hostEndpoint {
			if config != nil {
				return fail(6)
			}
			config = candidate
		}
	}
	if config == nil {
		return fail(5)
	}
	host, dev := config.resources.host, config.resources.device
	if host.control == nil {
		host.control = &dpa.ControlChannel{}
	}
	_, err := host.control.BeginPort(in[16:], port)
	if err == dpa.ErrBusy {
		return fail(6)
	}
	if err != nil {
		return fail(3)
	}
	deviceID := host.localPeer
	if packet := host.control.Outbound(); packet != nil {
		if err := m.deliverDeviceReceive(config.owner, deviceID, dev.localPeer, packet); err != nil {
			return fail(5)
		}
		host.control.MarkSent()
	}
	// Drain only this channel's already-scheduled work. This is bounded and does
	// not recurse into HandleEvents, pump data traffic, or fabricate a CQ wakeup.
	// On exhaustion the request remains pending for an identical register retry.
	owner := m.dispatchOwner()
	cq := m.cqs[dev.dpaReceiveCQ]
	if cq == nil {
		return fail(5)
	}
	for budget := 0; budget < 256 && !host.control.Ready(); budget++ {
		found := -1
		for i, w := range owner.ready {
			if w.model == m && (w.kind == workDPA && w.id == cq.dpaThread || w.kind == workDPASend && w.id == deviceID || w.kind == workDPACQArm && (w.id == dev.dpaReceiveCQ || w.id == dev.dpaSendCQ)) {
				found = i
				break
			}
		}
		if found < 0 {
			break
		}
		work := owner.ready[found]
		owner.ready = slices.Delete(owner.ready, found, found+1)
		delete(owner.queued, work)
		delete(owner.blocked, work)
		more, err := work.run()
		if more {
			owner.schedule(work)
		}
		if err != nil {
			return fail(5)
		}
	}
	if !host.control.Ready() {
		return fail(5)
	}
	result, status, err := host.control.Take()
	if err != nil {
		return fail(5)
	}
	if status != 0 {
		return fail(3)
	}
	copy(out[16:], result)
	return true
}

// AccessSiblingPCC is called only by the authenticated native card transport.
// It preserves the primary function's PCC ownership checks and executes the
// real program with the sibling's card-port index.
func (m *Model) AccessSiblingPCC(write bool, payload []byte) byte {
	if !m.enabled || m.plane != 0 || len(payload) != dpa.PPCCRegisterSize {
		return 7
	}
	in, out := make([]byte, 16+len(payload)), make([]byte, 16+len(payload))
	copy(in[16:], payload)
	m.pccRegisterPort(dpa.PPCCRegister, in, out, 1)
	switch out[0] {
	case 0:
		copy(payload, out[16:])
		return 0
	case 5:
		return 8
	case 6:
		return 1
	default:
		return 7
	}
}

func (m *Model) CanForwardPCC() bool {
	return m.plane != 0 && m.initialized && m.enabled && m.embedded && m.eswitchManager && m.parent == nil && m.sf == nil
}
