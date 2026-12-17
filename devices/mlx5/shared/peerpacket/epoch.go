// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package peerpacket

import "encoding/binary"

const EpochHeaderSize = 24

// Epoch packets bind a VF to its current attachment generation. Authentication
// of the physical peer and generation admission remain the caller's job.
func EncodeEpochInto(wire []byte, fn uint16, generation uint64, frame []byte) []byte {
	if fn == 0 || fn > 63 || generation == 0 || len(frame) < 14 || len(frame) > MaxFrame {
		return nil
	}
	size := EpochHeaderSize + len(frame)
	if cap(wire) < size {
		wire = make([]byte, size)
	} else {
		wire = wire[:size]
	}
	copy(wire, "MLX5PKT\x02")
	binary.LittleEndian.PutUint16(wire[8:], fn)
	binary.LittleEndian.PutUint16(wire[10:], uint16(len(frame)))
	clear(wire[12:16])
	binary.LittleEndian.PutUint64(wire[16:], generation)
	copy(wire[24:], frame)
	return wire
}
func DecodeEpoch(wire []byte) (uint16, uint64, []byte, bool) {
	if len(wire) < EpochHeaderSize+14 || len(wire) > EpochHeaderSize+MaxFrame || string(wire[:8]) != "MLX5PKT\x02" || binary.LittleEndian.Uint32(wire[12:16]) != 0 {
		return 0, 0, nil, false
	}
	fn, gen := binary.LittleEndian.Uint16(wire[8:]), binary.LittleEndian.Uint64(wire[16:])
	if fn == 0 || fn > 63 || gen == 0 || int(binary.LittleEndian.Uint16(wire[10:])) != len(wire)-EpochHeaderSize {
		return 0, 0, nil, false
	}
	return fn, gen, wire[24:], true
}
