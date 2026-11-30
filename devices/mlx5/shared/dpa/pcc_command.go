// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import "encoding/binary"

const PCCConfigObject uint16 = 0x4d

// PCCCreate is the public RP configuration envelope. CommandQP is the
// command-channel initiator QP, not a DPA process. CQs are completion queues,
// not thread IDs. Decoding conveys no ownership, activation, or PCC readiness.
// ProbeConfiguration retains the mode-specific bytes for semantic validation.
type PCCCreate struct {
	Owner              uint16
	CommandQP          uint32
	Control            byte
	Slot, Mode         byte
	ProbeConfiguration uint64
	CQs                []uint32
	Capacity           int
}

func DecodePCCCreate(in []byte, outputSize int) (PCCCreate, byte) {
	fail := func(status byte) (PCCCreate, byte) { return PCCCreate{}, status }
	if len(in) < 48 || len(in) > 2096 || (len(in)-48)%4 != 0 {
		return fail(0x50)
	}
	if outputSize < 16 {
		return fail(0x51)
	}
	if binary.BigEndian.Uint16(in) != CreateObject || binary.BigEndian.Uint16(in[6:]) != PCCConfigObject {
		return fail(2)
	}
	r := PCCCreate{Owner: binary.BigEndian.Uint16(in[2:]), CommandQP: binary.BigEndian.Uint32(in[24:]) & 0xffffff, Control: in[24], Slot: in[30] & 7, Mode: in[29] >> 4, ProbeConfiguration: binary.BigEndian.Uint64(in[32:]), Capacity: (len(in) - 48) / 4}
	count := int(in[28])
	if count > r.Capacity {
		return fail(3)
	}
	if r.Control != 0 && r.Control != 3 || r.Mode > 2 {
		return fail(2)
	}
	clean := append([]byte(nil), in...)
	clear(clean[:4])
	clear(clean[6:8])
	clear(clean[24:30])
	clean[30] &= ^byte(7)
	switch r.Mode {
	case 0:
		// Public builder: bits0,8..15,16..19,20 in the first options DWORD.
		v := binary.BigEndian.Uint32(clean[32:]) & ^uint32(0x001fff01)
		binary.BigEndian.PutUint32(clean[32:], v)
	case 1:
		clear(clean[32:40])
	case 2:
		v := binary.BigEndian.Uint32(clean[32:]) & ^uint32(0x0000ff0f)
		binary.BigEndian.PutUint32(clean[32:], v)
	}
	// Mode occupies only the upper nibble of byte29.
	clean[29] = in[29] & 15
	for i := 0; i < count; i++ {
		r.CQs = append(r.CQs, binary.BigEndian.Uint32(in[48+i*4:]))
		clear(clean[48+i*4 : 52+i*4])
	}
	for _, v := range clean {
		if v != 0 {
			return fail(3)
		}
	}
	return r, 0
}

// PCCModify contains the fields selected by the public RP builder's mask3.
// The command QP and worker CQ list remain those of the existing resource.
type PCCModify struct {
	Owner               uint16
	ID                  uint32
	Control, Slot, Mode byte
	ProbeConfiguration  uint64
	Capacity            int
}

func DecodePCCModify(in []byte, outputSize int) (PCCModify, byte) {
	fail := func(status byte) (PCCModify, byte) { return PCCModify{}, status }
	if len(in) < 48 || len(in) > 2096 || (len(in)-48)%4 != 0 {
		return fail(0x50)
	}
	if outputSize < 16 {
		return fail(0x51)
	}
	if binary.BigEndian.Uint16(in) != 0xa01 || binary.BigEndian.Uint16(in[6:]) != PCCConfigObject {
		return fail(2)
	}
	if binary.BigEndian.Uint64(in[16:]) != 3 {
		return fail(2)
	}
	id := binary.BigEndian.Uint32(in[8:])
	normalized := append([]byte(nil), in...)
	binary.BigEndian.PutUint16(normalized, CreateObject)
	clear(normalized[8:12])
	clear(normalized[16:24])
	r, status := DecodePCCCreate(normalized, outputSize)
	if status != 0 {
		return fail(status)
	}
	if r.CommandQP != 0 || len(r.CQs) != 0 {
		return fail(3)
	}
	return PCCModify{r.Owner, id, r.Control, r.Slot, r.Mode, r.ProbeConfiguration, r.Capacity}, 0
}

// PCCState matches the public doca_pcc_process_state_t and the RP status query
// translation. Returning ACTIVE requires an operational CC event path; merely
// creating or parsing a configuration does not establish this state.
type PCCState byte

const (
	PCCActive PCCState = iota
	PCCStandby
	PCCDeactivated
	PCCError
)
