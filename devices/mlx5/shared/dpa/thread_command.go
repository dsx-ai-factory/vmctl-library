// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import "encoding/binary"

const ThreadObject uint16 = 0x2b

// VirtualExecutionUnits is the stable software execution-unit identity space.
// Run serializes slices across all units; these are not host CPU identities.
const VirtualExecutionUnits = 256

// ThreadCreate describes the public FlexIO thread request. Context
// is the 72-byte device allocation populated by the host after object creation.
// It is not tp itself: the runtime thread header points to it at tp+0x20.
// Decoding validates framing only; adapters must validate process ownership and
// executable/context mappings before allocating or scheduling a thread.
type ThreadCreate struct {
	Owner                    uint16
	Process                  uint32
	Entry, Argument, Context uint64
	AffinityType             byte
	AffinityID               uint16
}

func DecodeThreadCreate(in []byte, outputSize int) (ThreadCreate, byte) {
	if len(in) != 144 {
		return ThreadCreate{}, 0x50
	}
	if outputSize < 16 {
		return ThreadCreate{}, 0x51
	}
	if binary.BigEndian.Uint16(in) != CreateObject || binary.BigEndian.Uint16(in[6:]) != ThreadObject {
		return ThreadCreate{}, 2
	}
	var fields [144]byte
	copy(fields[:], in)
	r := ThreadCreate{Owner: binary.BigEndian.Uint16(in[2:]), Process: binary.BigEndian.Uint32(in[32:]), Entry: binary.BigEndian.Uint64(in[40:]), Argument: binary.BigEndian.Uint64(in[48:]), Context: binary.BigEndian.Uint64(in[72:])}
	clear(fields[:4])
	clear(fields[6:8])
	clear(fields[32:36])
	clear(fields[40:56])
	clear(fields[72:80])
	r.AffinityType, r.AffinityID = in[57]&7, binary.BigEndian.Uint16(in[70:])
	if r.AffinityType > 1 || r.AffinityType == 0 && r.AffinityID != 0 || r.AffinityID >= VirtualExecutionUnits {
		return ThreadCreate{}, 3
	}
	fields[57] &^= 7
	clear(fields[70:72])
	// Group affinity, partition and alias attributes remain unsupported.
	for _, b := range fields {
		if b != 0 {
			return ThreadCreate{}, 3
		}
	}
	if r.Process == 0 || r.Entry == 0 || r.Entry&1 != 0 || r.Context == 0 || r.Context&7 != 0 || r.Context > ^uint64(0)-72 {
		return ThreadCreate{}, 3
	}
	return r, 0
}

// ThreadStart is the public modify-to-running request. A missing argument mask
// preserves the creation argument; an explicit mask can replace it with zero.
type ThreadStart struct {
	Owner           uint16
	ID              uint32
	Argument        uint64
	ReplaceArgument bool
}

func DecodeThreadStart(in []byte, outputSize int) (ThreadStart, byte) {
	if len(in) != 144 {
		return ThreadStart{}, 0x50
	}
	if outputSize < 16 {
		return ThreadStart{}, 0x51
	}
	if binary.BigEndian.Uint16(in) != 0xa01 || binary.BigEndian.Uint16(in[6:]) != ThreadObject {
		return ThreadStart{}, 2
	}
	mask := binary.BigEndian.Uint64(in[16:])
	if mask != 1 && mask != 3 {
		return ThreadStart{}, 2
	}
	// Public builder places requested state1 in byte58 (DWORD56 bits8..11).
	if binary.BigEndian.Uint32(in[56:]) != 0x100 {
		return ThreadStart{}, 2
	}
	var fields [144]byte
	copy(fields[:], in)
	r := ThreadStart{binary.BigEndian.Uint16(in[2:]), binary.BigEndian.Uint32(in[8:]), binary.BigEndian.Uint64(in[48:]), mask == 3}
	clear(fields[:4])
	clear(fields[6:12])
	clear(fields[16:24])
	clear(fields[56:60])
	if r.ReplaceArgument {
		clear(fields[48:56])
	}
	for _, b := range fields {
		if b != 0 {
			return ThreadStart{}, 3
		}
	}
	if r.ID == 0 {
		return ThreadStart{}, 3
	}
	return r, 0
}
