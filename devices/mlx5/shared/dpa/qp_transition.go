// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import "encoding/binary"

// QPTransition describes the public local RC transitions with no optional
// remote-read/atomic changes. It validates the complete 464-byte mailbox request.
type QPTransition struct {
	Owner    uint16
	ID, Peer uint32
	From, To byte
	Context  [232]byte
}

func DecodeQPTransition(in []byte, outputSize int) (QPTransition, byte) {
	fail := func(s byte) (QPTransition, byte) { return QPTransition{}, s }
	if len(in) != 464 {
		return fail(0x50)
	}
	if outputSize < 16 {
		return fail(0x51)
	}
	op := binary.BigEndian.Uint16(in)
	if op < 0x502 || op > 0x504 {
		return fail(2)
	}
	r := QPTransition{Owner: binary.BigEndian.Uint16(in[2:]), ID: binary.BigEndian.Uint32(in[8:]), From: byte(op - 0x502), To: byte(op - 0x501)}
	if r.ID == 0 || r.ID > 0xffffff {
		return fail(3)
	}
	clean := append([]byte(nil), in...)
	clear(clean[:4])
	clear(clean[8:12])
	clear(clean[192:196]) // user index
	switch op {
	case 0x502:
		if in[26] != 0x18 || in[85] > 1 {
			return fail(2)
		}
		clean[26] = 0
		clean[85] = 0
		// The public logger enables remote write on its receive QP. Preserve
		// the permission in Context; it does not bypass per-operation/key checks.
		clean[170] &^= 0x40
	case 0x503:
		r.Peer = binary.BigEndian.Uint32(in[44:])
		if r.Peer == 0 || r.Peer > 0xffffff || in[32]&31 != 0x1e || in[32]>>5 > 5 || in[48] != 0x80 || in[172] > 31 {
			return fail(2)
		}
		if in[85] > 1 {
			return fail(2)
		}
		clean[85] = 0
		clear(clean[44:48])
		clean[32] = 0
		clean[48] = 0
		clean[169] &^= 0xe0
		clear(clean[172:176])
	case 0x504:
		if in[56]&7 != 0 || in[138]&31 != 0 || in[144] != 0 {
			return fail(2)
		}
		clean[56] = 0
		clean[138] = 0
		clean[137] &^= 0xe7
		clear(clean[145:148])
	}
	for _, v := range clean {
		if v != 0 {
			return fail(2)
		}
	}
	copy(r.Context[:], in[24:256])
	return r, 0
}
