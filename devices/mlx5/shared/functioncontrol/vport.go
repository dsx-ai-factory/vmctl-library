// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package functioncontrol

import "encoding/binary"

// VportSnapshot carries observed host state, never a manager policy or DMA
// address. Nonce binds the observation to the current host-control handshake.
type VportSnapshot struct {
	Nonce        uint64
	Admin        byte
	Up           bool
	Context      [256]byte
	Counts       [3]byte
	Lists        [3][512]byte
	CapsValid    bool
	CurrentCaps  [256]byte
	MaximumCaps  [256]byte
	CurrentCaps2 [256]byte
	MaximumCaps2 [256]byte
	// Unicast, multicast and broadcast; RX packets/bytes, TX packets/bytes.
	Counters [3][4]uint64
}

const VportSize = 2936

func (v VportSnapshot) Encode() [VportSize]byte {
	var b [VportSize]byte
	copy(b[:8], "MLX5VP05")
	binary.BigEndian.PutUint64(b[8:16], v.Nonce)
	b[16] = v.Admin
	if v.Up {
		b[17] = 1
	}
	copy(b[18:21], v.Counts[:])
	if v.CapsValid {
		b[21] = 1
	}
	copy(b[1816:2072], v.CurrentCaps[:])
	copy(b[2072:2328], v.MaximumCaps[:])
	copy(b[2328:2584], v.CurrentCaps2[:])
	copy(b[2584:2840], v.MaximumCaps2[:])
	copy(b[24:280], v.Context[:])
	for k := range v.Lists {
		copy(b[280+k*512:], v.Lists[k][:])
	}
	for class, counters := range v.Counters {
		for field, value := range counters {
			binary.BigEndian.PutUint64(b[2840+class*32+field*8:], value)
		}
	}
	return b
}
func DecodeVport(b []byte) (VportSnapshot, bool) {
	if len(b) != VportSize || string(b[:8]) != "MLX5VP05" || b[16] > 2 || b[17] > 1 || b[21] > 1 {
		return VportSnapshot{}, false
	}
	for _, v := range b[22:24] {
		if v != 0 {
			return VportSnapshot{}, false
		}
	}
	v := VportSnapshot{Nonce: binary.BigEndian.Uint64(b[8:16]), Admin: b[16], Up: b[17] == 1}
	if v.Nonce == 0 {
		return VportSnapshot{}, false
	}
	v.CapsValid = b[21] == 1
	copy(v.CurrentCaps[:], b[1816:2072])
	copy(v.MaximumCaps[:], b[2072:2328])
	copy(v.CurrentCaps2[:], b[2328:2584])
	copy(v.MaximumCaps2[:], b[2584:2840])
	for class := range v.Counters {
		for field := range v.Counters[class] {
			v.Counters[class][field] = binary.BigEndian.Uint64(b[2840+class*32+field*8:])
		}
	}
	copy(v.Context[:], b[24:280])
	copy(v.Counts[:], b[18:21])
	for k := range v.Lists {
		if v.Counts[k] > 64 {
			return VportSnapshot{}, false
		}
		copy(v.Lists[k][:], b[280+k*512:280+(k+1)*512])
		size := 8
		if k == 2 {
			size = 4
		}
		for _, padding := range v.Lists[k][int(v.Counts[k])*size:] {
			if padding != 0 {
				return VportSnapshot{}, false
			}
		}
	}
	return v, true
}
