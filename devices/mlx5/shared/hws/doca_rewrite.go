// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package hws

import (
	"encoding/binary"
)

// Decode mlx5 descriptors here; the shared executor only sees logical fields.
func InlinePacketSet(param []byte) ([8]byte, bool) {
	var op [8]byte
	if len(param) != 16 {
		return op, false
	}
	copy(op[:4], param[:4])
	f := binary.BigEndian.Uint16(op[:2]) & 0xfff
	return op, op[0]>>4 == 1 && (PacketSetField(f) || f == 0x15 || f == 0x16) && validPatternOp(op) && allZero(param[8:])
}
func PacketSetField(f uint16) bool {
	switch f {
	case 1, 2, 4, 5, 6, 8, 9, 0xa, 0xb, 0xc, 0x17:
		return true
	}
	return false
}
func patternHasRewriteActions(ops [][8]byte) bool {
	for _, op := range ops {
		if (op[0]>>4 == 1 || op[0]>>4 == 2) && PacketSetField(binary.BigEndian.Uint16(op[:2])&0xfff) {
			return true
		}
	}
	return false
}

func (p *Packet) applyDOCARewrite(ops [][8]byte, args []byte, match *[512]byte) bool {
	var small [32]rewriteOperation
	decoded := small[:]
	if len(ops) > len(small) {
		decoded = make([]rewriteOperation, len(ops))
	}
	plan := RewritePlan{operations: decoded[:len(ops)]}
	if err := plan.decode(ops); err != nil {
		return false
	}
	frame, err := plan.Apply(p.Frame, p.Owned, args, match)
	if err != nil {
		return false
	}
	p.Frame, p.Owned = frame, true
	return true
}

func packetSetField(f uint16) bool { return PacketSetField(f) }
