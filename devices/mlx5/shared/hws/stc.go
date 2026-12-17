// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package hws

import (
	"encoding/binary"
	"fmt"
)

// STCDescriptor is a validated NEW_STC wire descriptor. Validation says nothing
// about whether referenced objects exist, are owned by the caller, or are live.
type STCDescriptor struct {
	Context                     [128]byte
	Parameter                   [16]byte
	Direction, Position, Action byte
	Target                      uint32
}

// DescriptorError preserves the firmware rejection category at the adapter
// boundary. Status 2 is unsupported; status 3 is a malformed parameter.
type DescriptorError struct {
	Status    byte
	Condition string
}

func (e *DescriptorError) Error() string {
	return fmt.Sprintf("mlx5 STC descriptor rejected: %s", e.Condition)
}

func DecodeSTC(direction byte, ctx []byte) (STCDescriptor, error) {
	var d STCDescriptor
	reject := func(status byte, condition string) (STCDescriptor, error) {
		return STCDescriptor{}, &DescriptorError{status, condition}
	}
	if len(ctx) != 128 {
		return reject(3, "descriptor must contain 128 bytes")
	}
	if binary.BigEndian.Uint64(ctx[:8]) != 1 || !allZero(ctx[8:16]) || (ctx[16] != 0 && ctx[16] != 2) || ctx[17] != 0 || !allZero(ctx[20:32]) || !allZero(ctx[48:]) {
		return reject(3, "selector, reparse or reserved fields")
	}
	position, action := ctx[18], ctx[19]
	if ctx[16] != 0 && action != 6 && action != 8 && action != 9 && action != 0x0e && action != 0x0b {
		return reject(3, "reparse is unsupported for this action")
	}
	param := ctx[32:48]
	switch action {
	case 9:
		// HEADER_REMOVE, decap=1, packet-start -> inner-MAC. Packet
		// execution is bounded to VXLAN, option-free Ethernet Geneve and GREv0;
		// arbitrary anchors, other options and nested traversal stay unsupported.
		if position != 5 || param[0] != 0x58 || param[1] != 0 || param[2] != 0x13 || !allZero(param[3:]) {
			return reject(3, "VXLAN decapsulation anchors, position or reserved fields")
		}
	case 8:
		// Linux hws/{prm.h,cmd.c,action.c}: REMOVE_WORDS at the first
		// VLAN anchor, zero offset, in 16-bit words. The shared double-pop
		// STC is allocated during HWS namespace initialization.
		if position != 5 || param[0] != 0x70 || param[1] != 2 || param[2] != 0 || (param[3] != 2 && param[3] != 4) || !allZero(param[4:]) {
			return reject(3, "VLAN removal anchor, size, position or reserved fields")
		}
	case 0x80:
		if position != 3 || !allZero(param[4:]) {
			return reject(3, "indexed STE jump position or definer/hash fields")
		}
	case 0x12:
		if direction != 0xa && direction != 0xb && direction != 0xc {
			return reject(2, "policer requires FDB direction")
		}
		if position != 6 || param[4] != 0x52 || !allZero(param[5:]) {
			return reject(3, "policer position or return register")
		}
	case 0x0b:
		vlan := param[0] == 0x44 && param[1] == 0 && param[2] == 6 && param[3] == 2 && allZero(param[4:])
		encap := param[0] == 0x48 && param[1] == 0 && param[2] == 0 && ValidHeaderInsertSize(uint32(param[3])*2) && allZero(param[8:])
		if position != 6 || (!vlan && !encap) {
			return reject(3, "encapsulation format or position")
		}
	case 0x0e:
		if position != 6 || !allZero(param[8:]) {
			return reject(3, "modify-list position or reserved fields")
		}
	case 5, 6:
		ether := action == 6 && binary.BigEndian.Uint16(param[:2]) == 0x1003 && param[2] == 0 && param[3] == 16 && allZero(param[4:])
		_, metadata := ParseMetadataAction(param[:8])
		metadata = metadata && param[0]>>4 == map[byte]byte{5: 3, 6: 1}[action] && allZero(param[8:])
		_, packet := InlinePacketSet(param)
		if position != 6 || (!ether && !metadata && !(action == 6 && packet)) {
			return reject(3, "single SET/COPY operand or position")
		}
	case 0:
		if (position != 0 && position != 5 && position != 6 && position != 7) || !allZero(param) {
			return reject(3, "NOP position or operand")
		}
	case 0x84:
		// Retain the bounded live-vendor compatibility surface: raw ALLOW
		// occurs for FDB MISS, including unified domain 0xc. The adapter owns
		// its routing interpretation; this decoder makes no silicon claim.
		if direction != 0 && direction != 1 && direction != 0xa && direction != 0xb && direction != 0xc {
			return reject(2, "unsupported ALLOW direction")
		}
		if position != 3 || !allZero(param) {
			return reject(3, "ALLOW position or operand")
		}
	case 0x83:
		if position != 3 || !allZero(param) {
			return reject(3, "DROP position or operand")
		}
	case 0x87:
		if (direction != 0xa && direction != 0xb && direction != 0xc) || position != 3 || param[0] != 0 || !allZero(param[4:]) {
			return reject(3, "FDB RX jump direction, position or fields")
		}
	case 0x82:
		if position != 3 || param[0] != 0 || !allZero(param[4:]) {
			return reject(3, "table jump position or fields")
		}
	case 0x81:
		if (direction != 0 && direction != 0xa) || position != 3 || param[0] != 0 || !allZero(param[4:]) {
			return reject(3, "TIR direction, position or fields")
		}
	case 0x85, 0x86:
		if direction == 0 || direction == 1 || position != 3 {
			return reject(3, "vport jump direction or position")
		}
	case 0x0c:
		if (direction != 0 && direction != 0xa) || position != 5 || !allZero(param) {
			return reject(3, "TAG direction, position or operand")
		}
	case 0x14:
		if position != 0 || !allZero(param[4:]) {
			return reject(3, "counter position or operand")
		}
	default:
		return reject(2, "unsupported action")
	}
	copy(d.Context[:], ctx)
	clear(d.Context[:8])
	d.Context[17] = direction
	copy(d.Parameter[:], param)
	d.Direction, d.Position, d.Action, d.Target = direction, position, action, binary.BigEndian.Uint32(param[:4])
	return d, nil
}
