// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: Apache-2.0

package model

import "github.com/nvidia-dev/vmctl/shared/mlx5/functioncontrol"

func (m *Model) queryHostFunctions(in, out []byte) error {
	// This profile has one host PF and no VFs. The disabled bit reports the
	// same policy that ENABLE/DISABLE_HCA sends to the separately owned host.
	functioncontrol.QueryInventory(in, out, m.embedded, functioncontrol.Inventory{Enabled: m.hostEnabled})
	return nil
}

const (
	hwsDefiner = 0x18
	hwsSTE     = 0x42
	hwsSTC     = 0x40
)

func isSteeringObject(kind uint16) bool {
	return kind == hwsPattern || kind == hwsARG || kind == hwsDefiner || kind == hwsSTE || kind == hwsSTC || kind == hwsRTC
}

func (m *Model) rejectSteeringObject(op uint16, in, out []byte) error {
	if len(in) < 16 {
		m.resourceFailure(out, 0x50)
		return nil
	}
	if len(out) < 16 {
		m.resourceFailure(out, 0x51)
		return nil
	}
	if !m.initialized {
		m.resourceFailure(out, 4)
		return nil
	}

	m.resourceFailure(out, 3)
	return nil
}

const hwsARG = 0x23

func (m *Model) queryExtendedCaps(group uint16, in, out []byte) {
	if len(in) != 16 || !allZero(in[4:6]) || !allZero(in[8:]) {
		m.resourceFailure(out, 3)
		return
	}
	if group == 0x20 {
		caps := m.general2Caps()
		copy(out[16:], caps[:])
		return
	}

	m.resourceFailure(out, 2)
	return
}

const hwsPattern = 0x43

const (
	opAllocSF    = 0x113
	opDeallocSF  = 0x114
	opQueryVHCA  = 0xb0d
	opModifyVHCA = 0xb0e
)

func (m *Model) rejectSFCommand(op uint16, in, out []byte) error {
	inSize, outSize := 16, 16
	if op == opModifyVHCA {
		inSize = 32
	}
	if op == opQueryVHCA {
		outSize = 32
	}
	if len(in) != inSize {
		m.resourceFailure(out, 0x50)
		return nil
	}
	if len(out) < outSize {
		m.resourceFailure(out, 0x51)
		return nil
	}

	m.resourceFailure(out, 2)
	return nil
}

// hostMaximumCaps describes the configured physical host slot, independently
// of whether its guest frontend has booted or enabled the HCA.
func (m *Model) hostMaximumCaps() [256]byte {
	caps := generalCaps()
	set(caps[:], "cmd_hca_cap", "vhca_id", 1+2*uint64(m.plane))
	set(caps[:], "cmd_hca_cap", "native_port_num", 1+uint64(m.plane))
	return caps
}

func (m *Model) maximumCaps() [256]byte {
	caps := m.hostMaximumCaps()
	if m.embedded {
		set(caps[:], "cmd_hca_cap", "vhca_id", 2+2*uint64(m.plane))
		// Stock aging queries align their base to four counters. Advertising zero
		// here means a one-counter query and prevents progress for IDs 1..3.
		set(caps[:], "cmd_hca_cap", "log_max_flow_counter_bulk", 7)
		set(caps[:], "cmd_hca_cap", "max_flow_counter_15_0", flowCounterLimit)
		if m.eswitchManager {
			set(caps[:], "cmd_hca_cap", "eswitch_manager", 1)
			set(caps[:], "cmd_hca_cap", "vport_group_manager", 1)
		}
		set(caps[:], "cmd_hca_cap", "roce", 0)
		set(caps[:], "cmd_hca_cap", "rc", 0)
	}
	return caps
}

func (m *Model) objectLimit(kind uint16) uint32 {
	return 64
}

func (m *Model) Close() {
	m.Reset()
}

func (m *Model) setVFEnabled(function uint16, enabled bool, out []byte) {
	m.resourceFailure(out, 3)
}

func (m *Model) rejectHairpinCommand(kind uint16, action int, layout string, uid uint16, id uint32, obj *nicObject, in, out []byte) bool {
	if kind != 0x904 && kind != 0x908 {
		return false
	}
	creating := action == 0 && len(in) >= 272 && get(in[32:], layout, "hairpin") == 1
	if !creating {
		return false
	}

	m.resourceFailure(out, 3)
	return true
}

func (m *Model) dispatchReceive(rq *nicObject, frame []byte, tag, registerB uint32, match [512]byte, hops byte) (bool, error) {
	return m.receiveMetadata(rq, frame, tag, registerB)
}

func (m *Model) validFlowMask(mask []byte) bool {
	return validMatchMask(mask)
}

const hwsRTC = 0x41
const sharedSteeringUID uint16 = 0xffff

// GENERAL_2 is immutable in this profile, so current and maximum agree. Keep
// local responses and host observations sourced from the same definition.
func (m *Model) general2Caps() [256]byte {
	// No migration, cross-VHCA objects, generate-WQE or extended reformat support.
	return [256]byte{}
}
