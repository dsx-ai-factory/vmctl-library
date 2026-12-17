// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package privilege

import (
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/nvconfig"
)

func zeros(data []byte) bool {
	for _, v := range data {
		if v != 0 {
			return false
		}
	}
	return true
}

// StaticRegister exposes an immutable configured management policy through MFT.
// Matching SETs are idempotent; they neither create a second mode nor elevate a
// host. Role and mode must come from the owning model's authenticated attachment
// and existing capability policy. Restriction bits retain DecodeTLV's bounded
// compatibility semantics; independent tracer/rshim hardware is not advertised.
func StaticRegister(role Role, mode Mode, id uint16, write bool, data []byte) (byte, bool) {
	switch id {
	case 0x9034: // MNVGC: factory/current reads and one external host from the DPU.
		if write {
			return 6, true
		}
		if len(data) != 16 || !zeros(data) || !mode.Valid() || (role != Host && role != DPU) {
			return 7, true
		}
		flags := uint32(3)
		if role == DPU {
			flags |= 4
		}
		binary.BigEndian.PutUint32(data, flags)
	case 0x904a: // MMHI: one external host, one embedded management function.
		if write {
			return 6, true
		}
		if len(data) != 128 || !zeros(data) || !mode.Valid() || (role != Host && role != DPU) {
			return 7, true
		}
		if role == DPU {
			binary.BigEndian.PutUint32(data[4:], 1)
		}
		mask := uint32(1)
		if role == DPU || mode == ZeroTrust {
			mask = 3
		}
		binary.BigEndian.PutUint32(data[8:], mask)
	case 0x9030: // MNVQC: type-zero probe and unsupported types have no TLV capabilities.
		if write {
			return 6, true
		}
		if len(data) != 8 || !mode.Valid() || (role != Host && role != DPU) {
			return 7, true
		}
		support := uint32(0)
		if binary.BigEndian.Uint32(data) == NVHostPrivilege {
			support = 3
		}
		if !nvconfig.CapabilityReply(data, support) {
			return 7, true
		}
	case 0x9024: // MNVDA: NEXT/CURRENT/FACTORY are the configured policy.
		if len(data) < 12 || binary.BigEndian.Uint32(data[4:]) != NVHostPrivilege {
			return 0, false
		}
		tlv, valid := nvconfig.DecodeTLV(data)
		if !valid || !mode.Valid() {
			return 7, true
		}
		access := tlv.Access
		requested, status := DecodeTLV(role, write, access == 2, tlv.Value)
		if status != 0 {
			return status, true
		}
		if write && (access != 0 || requested != mode) {
			return 6, true
		}
		if !tlv.Reply(data, EncodeTLV(mode)) {
			return 7, true
		}
	default:
		return 0, false
	}
	return 0, true
}
