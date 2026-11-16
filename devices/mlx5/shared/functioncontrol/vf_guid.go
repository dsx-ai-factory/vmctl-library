// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package functioncontrol

import "encoding/binary"

// VFGUIDPolicy carries explicitly selected slot defaults, including a zero GUID.
// It shares the authenticated PF session but has an independent revision stream.
type VFGUIDPolicy struct {
	Function        uint16
	Fields          byte
	Node, Port      uint64
	Nonce, Revision uint64
}

func (p VFGUIDPolicy) Valid() bool {
	return p.Fields != 0 && p.Fields & ^byte(3) == 0 && (p.Fields&1 != 0 || p.Node == 0) && (p.Fields&2 != 0 || p.Port == 0)
}
func (p VFGUIDPolicy) Encode() [48]byte {
	var b [48]byte
	copy(b[:8], "MLX5VG01")
	binary.BigEndian.PutUint16(b[8:], p.Function)
	b[10] = p.Fields
	binary.BigEndian.PutUint64(b[16:], p.Node)
	binary.BigEndian.PutUint64(b[24:], p.Port)
	binary.BigEndian.PutUint64(b[32:], p.Nonce)
	binary.BigEndian.PutUint64(b[40:], p.Revision)
	return b
}
func DecodeVFGUIDPolicy(b []byte) (VFGUIDPolicy, bool) {
	if len(b) != 48 || string(b[:8]) != "MLX5VG01" {
		return VFGUIDPolicy{}, false
	}
	for _, v := range b[11:16] {
		if v != 0 {
			return VFGUIDPolicy{}, false
		}
	}
	p := VFGUIDPolicy{Function: binary.BigEndian.Uint16(b[8:]), Fields: b[10], Node: binary.BigEndian.Uint64(b[16:]), Port: binary.BigEndian.Uint64(b[24:]), Nonce: binary.BigEndian.Uint64(b[32:]), Revision: binary.BigEndian.Uint64(b[40:])}
	return p, p.Function > 0 && p.Function <= 63 && p.Nonce != 0 && p.Revision != 0 && p.Valid()
}
