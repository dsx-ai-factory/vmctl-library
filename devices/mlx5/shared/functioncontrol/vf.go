// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package functioncontrol

import "encoding/binary"

const VFStateSize = 32 + VportSize

type VFState struct {
	Function, Total, Count uint16
	Generation             uint64
	Present                bool
	Vport                  VportSnapshot
}

func (s VFState) Encode() [VFStateSize]byte {
	var b [VFStateSize]byte
	copy(b[:8], "MLX5VF01")
	binary.BigEndian.PutUint16(b[8:], s.Function)
	binary.BigEndian.PutUint16(b[10:], s.Total)
	binary.BigEndian.PutUint16(b[12:], s.Count)
	if s.Present {
		b[14] = 1
	}
	binary.BigEndian.PutUint64(b[16:], s.Generation)
	v := s.Vport.Encode()
	copy(b[32:], v[:])
	return b
}
func DecodeVFState(b []byte) (VFState, bool) {
	if len(b) != VFStateSize || string(b[:8]) != "MLX5VF01" || b[14] > 1 || b[15] != 0 || binary.BigEndian.Uint64(b[24:32]) != 0 {
		return VFState{}, false
	}
	s := VFState{Function: binary.BigEndian.Uint16(b[8:]), Total: binary.BigEndian.Uint16(b[10:]), Count: binary.BigEndian.Uint16(b[12:]), Generation: binary.BigEndian.Uint64(b[16:]), Present: b[14] == 1}
	if s.Function == 0 || s.Function > 63 || s.Function > s.Total || s.Total > 63 || s.Count > s.Total || s.Generation == 0 || s.Present && s.Function > s.Count {
		return VFState{}, false
	}
	v, ok := DecodeVport(b[32:])
	if !ok {
		return VFState{}, false
	}
	s.Vport = v
	return s, true
}

type VFPolicy struct {
	Function          uint16
	Admin             byte
	Nonce, Generation uint64
}

func (p VFPolicy) Encode() [32]byte {
	var b [32]byte
	copy(b[:8], "MLX5VA01")
	binary.BigEndian.PutUint16(b[8:], p.Function)
	b[10] = p.Admin
	binary.BigEndian.PutUint64(b[16:], p.Nonce)
	binary.BigEndian.PutUint64(b[24:], p.Generation)
	return b
}
func DecodeVFPolicy(b []byte) (VFPolicy, bool) {
	if len(b) != 32 || string(b[:8]) != "MLX5VA01" || b[10] > 2 {
		return VFPolicy{}, false
	}
	for _, v := range b[11:16] {
		if v != 0 {
			return VFPolicy{}, false
		}
	}
	p := VFPolicy{Function: binary.BigEndian.Uint16(b[8:]), Admin: b[10], Nonce: binary.BigEndian.Uint64(b[16:]), Generation: binary.BigEndian.Uint64(b[24:])}
	return p, p.Function > 0 && p.Function <= 63 && p.Nonce != 0 && p.Generation != 0
}
