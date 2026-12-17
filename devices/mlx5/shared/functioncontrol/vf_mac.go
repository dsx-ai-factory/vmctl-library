// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package functioncontrol

import "encoding/binary"

// VFMACPolicy configures a slot default even before its VF frontend exists.
// The authenticated PF session nonce and increasing revision fence stale writes.
type VFMACPolicy struct {
	Function        uint16
	MAC             [6]byte
	Nonce, Revision uint64
}

func ValidVFMAC(mac [6]byte) bool { return mac != [6]byte{} && mac[0]&1 == 0 }
func (p VFMACPolicy) Encode() [32]byte {
	var b [32]byte
	copy(b[:8], "MLX5VM01")
	binary.BigEndian.PutUint16(b[8:], p.Function)
	copy(b[10:16], p.MAC[:])
	binary.BigEndian.PutUint64(b[16:], p.Nonce)
	binary.BigEndian.PutUint64(b[24:], p.Revision)
	return b
}
func DecodeVFMACPolicy(b []byte) (VFMACPolicy, bool) {
	if len(b) != 32 || string(b[:8]) != "MLX5VM01" {
		return VFMACPolicy{}, false
	}
	p := VFMACPolicy{Function: binary.BigEndian.Uint16(b[8:]), Nonce: binary.BigEndian.Uint64(b[16:]), Revision: binary.BigEndian.Uint64(b[24:])}
	copy(p.MAC[:], b[10:16])
	return p, p.Function > 0 && p.Function <= 63 && p.Nonce != 0 && p.Revision != 0 && ValidVFMAC(p.MAC)
}
