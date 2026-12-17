// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

// Package peerpacket encodes mlx5 Ethernet messages without SDK or DMA ownership.
// Callers must authenticate peer membership independently of the wire function.
package peerpacket

import "encoding/binary"

const Magic = "MLX5PKT\x01"

// Transport ceiling includes tunnel headroom; each device enforces its own MTU.
const MaxFrame = 9700 + 22
const HeaderSize = 16

func Encode(function uint16, frame []byte) []byte {
	return EncodeInto(nil, function, frame)
}

// encodeInto reuses caller-owned scratch. Peers.TrySend copies the payload
// before returning, so the scratch can be reused immediately after that call.
func EncodeInto(wire []byte, function uint16, frame []byte) []byte {
	if len(frame) < 14 || len(frame) > MaxFrame || function > 63 {
		return nil
	}
	size := 16 + len(frame)
	if cap(wire) < size {
		wire = make([]byte, size)
	} else {
		wire = wire[:size]
	}
	clear(wire[12:16])
	copy(wire, Magic)
	binary.LittleEndian.PutUint16(wire[8:10], function)
	binary.LittleEndian.PutUint16(wire[10:12], uint16(len(frame)&0xffff))
	copy(wire[16:], frame)
	return wire
}
func Decode(wire []byte) (uint16, []byte, bool) {
	if len(wire) < 30 || len(wire) > 16+MaxFrame || string(wire[:8]) != Magic || binary.LittleEndian.Uint32(wire[12:16]) != 0 {
		return 0, nil, false
	}
	fn := binary.LittleEndian.Uint16(wire[8:10])
	length := int(binary.LittleEndian.Uint16(wire[10:12]))
	if fn > 63 || length != len(wire)-16 {
		return 0, nil, false
	}
	return fn, wire[16:], true
}
