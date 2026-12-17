// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package nvconfig

import (
	"bytes"
	"encoding/binary"
)

type FixedProfile struct {
	Value         []byte
	MatchingWrite bool
}

// FixedRegister exposes only caller-supplied immutable profiles. A successful
// SET requires both owning-model authority and exact equality to that profile.
func FixedRegister(allowWrite bool, id uint16, write bool, data []byte, lookup func(uint32) (FixedProfile, bool)) (byte, bool) {
	var kind uint32
	switch id {
	case 0x9030:
		if len(data) != 8 {
			return 0, false
		}
		kind = binary.BigEndian.Uint32(data)
	case 0x9024:
		if len(data) < 8 {
			return 0, false
		}
		kind = binary.BigEndian.Uint32(data[4:])
	default:
		return 0, false
	}
	profile, ok := lookup(kind)
	if !ok {
		return 0, false
	}
	if id == 0x9030 {
		if write {
			return 6, true
		}
		support := uint32(1)
		if profile.MatchingWrite {
			support |= 2
		}
		if !CapabilityReply(data, support) {
			return 7, true
		}
		return 0, true
	}
	tlv, ok := DecodeTLV(data)
	if !ok {
		return 7, true
	}
	if write && (!allowWrite || !profile.MatchingWrite || tlv.Access != 0) {
		return 6, true
	}
	if write && !bytes.Equal(tlv.Value, profile.Value) {
		return 7, true
	}
	if !tlv.Reply(data, profile.Value) {
		return 7, true
	}
	return 0, true
}

// CapabilityReply preserves the documented host_id_valid selector metadata.
// It never interprets request metadata as management authority.
func CapabilityReply(data []byte, support uint32) bool {
	if len(data) != 8 || support&^uint32(3) != 0 {
		return false
	}
	flags := binary.BigEndian.Uint32(data[4:])
	if flags & ^uint32(1<<9) != 0 {
		return false
	}
	binary.BigEndian.PutUint32(data[4:], flags|support)
	return true
}
