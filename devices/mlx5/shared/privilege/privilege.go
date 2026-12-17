// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

// Package privilege owns the BlueField host-management policy shared by the
// device profiles. Caller roles must come from authenticated attachments, never
// from request bytes. Persistence and publication remain with the device owner.
package privilege

import "encoding/binary"

type Role uint64

const (
	Host Role = 1
	DPU  Role = 2
)

type Mode uint32

const (
	TrustedHost Mode = 1
	ZeroTrust   Mode = 2
)

func (m Mode) Valid() bool { return m == TrustedHost || m == ZeroTrust }
func (m Mode) String() string {
	switch m {
	case TrustedHost:
		return "trusted-host"
	case ZeroTrust:
		return "zero-trust"
	default:
		return "invalid"
	}
}

// CanManage never grants authority for an unknown role or mode.
func CanManage(role Role, mode Mode) bool {
	return mode.Valid() && (role == DPU || role == Host && mode == TrustedHost)
}

const (
	NVHostPrivilege uint32 = 0x07000083
	Limited         uint32 = 0x10000000
	// BF3 accepts the four documented restriction bits together with LIMITED.
	// They do not establish independent modeled hardware features.
	RestrictionMask uint32 = 0x0f
)

// DecodeTLV validates the bounded mstprivhost privilege word. A host may query
// it, but only the authenticated DPU may request a change, even in trusted mode.
func DecodeTLV(role Role, write, factory bool, data []byte) (Mode, byte) {
	if role != Host && role != DPU || len(data) < 4 || write && len(data) != 4 {
		return 0, 7
	}
	if !write {
		return 0, 0
	}
	if factory || role != DPU {
		return 0, 6
	}
	word := binary.BigEndian.Uint32(data)
	if word & ^(Limited|RestrictionMask) != 0 {
		return 0, 7
	}
	if word&Limited != 0 {
		return ZeroTrust, 0
	}
	return TrustedHost, 0
}

func EncodeTLV(mode Mode) []byte {
	word := uint32(0)
	if mode != TrustedHost { // Unknown authority must never report privileged.
		word = Limited
	}
	out := make([]byte, 4)
	binary.BigEndian.PutUint32(out, word)
	return out
}
