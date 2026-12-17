// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package ethernet

import "encoding/binary"

// ValidVLANHeader checks a firmware flow-action VLAN word, in Ethernet byte
// order (TPID, PCP/DEI/VID). Double-action capability is separate from this word.
func ValidVLANHeader(header uint32) bool {
	return (header>>16 == 0x8100 || header>>16 == 0x88a8) && header&0xfff != 0xfff
}

// EditVLAN removes at most one outer tag, then prepends an optional tag. It
// preserves inner tags and payload and never mutates the caller's packet.
// Popping an untagged packet is a no-op. Zero push means no insertion.
func EditVLAN(frame []byte, pop bool, push uint32, maximum int) ([]byte, bool) {
	if len(frame) < 14 || len(frame) > maximum || push != 0 && !ValidVLANHeader(push) {
		return nil, false
	}
	// Validate every existing tag before changing the outer header.
	for at := 12; ; at += 4 {
		kind := binary.BigEndian.Uint16(frame[at : at+2])
		if kind != 0x8100 && kind != 0x88a8 {
			break
		}
		if len(frame) < at+6 {
			return nil, false
		}
	}
	start := 12
	kind := binary.BigEndian.Uint16(frame[12:14])
	if pop && (kind == 0x8100 || kind == 0x88a8) {
		start += 4
	}
	extra := 0
	if push != 0 {
		extra = 4
	}
	size := 12 + extra + len(frame) - start
	if size > maximum {
		return nil, false
	}
	if start == 12 && extra == 0 {
		return frame, true
	}
	out := make([]byte, size)
	copy(out, frame[:12])
	if extra != 0 {
		binary.BigEndian.PutUint32(out[12:16], push)
	}
	copy(out[12+extra:], frame[start:])
	return out, true
}
