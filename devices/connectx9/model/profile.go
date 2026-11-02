// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: Apache-2.0

package model

func (m *Model) queryHostFunctions(in, out []byte) error {
	if len(in) != 16 {
		out[0] = 0x50
		return nil
	}
	if len(out) < 128 {
		out[0] = 0x51
		return nil
	}

	out[0] = 2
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
		// All optional cap-2 extensions are absent: jumbo SELECT, cross-VHCA,
		// generate-WQE, header reformat and extended general-object advertising.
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

func (m *Model) maximumCaps() [256]byte {
	caps := generalCaps()
	set(caps[:], "cmd_hca_cap", "vhca_id", 1)
	return caps
}

func (m *Model) objectLimit(kind uint16) uint32 {
	return 64
}

func (m *Model) switchCaps(group uint16, out []byte) {
	out[0] = 2
	return
}

func (m *Model) Close() {
	m.Reset()
}

func (m *Model) setVFEnabled(function uint16, enabled bool, out []byte) {
	m.resourceFailure(out, 3)
}

func (m *Model) modifyHeaderCommand(op uint16, in, out []byte) error {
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
