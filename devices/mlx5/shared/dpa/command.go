// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import "encoding/binary"

const (
	WindowObject  uint16 = 0x39
	MemoryObject  uint16 = 0x28
	ProcessObject uint16 = 0x2a
	CreateObject  uint16 = 0xa00
	QueryObject   uint16 = 0xa02
	DestroyObject uint16 = 0xa03
)

// Request is a structurally decoded general-object request. UID is untrusted
// input, not authorization. Context bytes are copied and remain opaque: callers
// MUST validate their semantics and dependencies before allocating resources.
// This decoder neither advertises capabilities nor produces success replies.
type Request struct {
	Opcode, UID, Kind uint16
	ID                uint32
	Context           [256]byte
	ContextSize       int
}

// DecodeRequest validates framing for the bounded DPA process/memory command
// forms emitted by public FlexIO26.01.3154. It returns mlx5 command status codes.
// MODIFY and bulk allocations are intentionally unsupported until their state
// transitions are implemented. No state or caller buffers are changed on error.
func DecodeRequest(in []byte, outputSize int) (Request, byte) {
	fail := func(status byte) (Request, byte) { return Request{}, status }
	if len(in) < 16 {
		return fail(0x50)
	}
	r := Request{Opcode: binary.BigEndian.Uint16(in), UID: binary.BigEndian.Uint16(in[2:]), Kind: binary.BigEndian.Uint16(in[6:]), ID: binary.BigEndian.Uint32(in[8:])}
	size := 0
	switch r.Kind {
	case MemoryObject, WindowObject, UARObject, OutboxObject:
		size = 80
	case ThreadObject:
		size = 144
	case ProcessObject:
		size = 272
	default:
		return fail(2)
	}
	inSize, outSize := 16, 16
	switch r.Opcode {
	case CreateObject:
		inSize = size
	case QueryObject:
		outSize = size
	case DestroyObject:
	default:
		return fail(2)
	}
	if len(in) != inSize {
		return fail(0x50)
	}
	if outputSize < outSize {
		return fail(0x51)
	}
	if binary.BigEndian.Uint16(in[4:]) != 0 || binary.BigEndian.Uint32(in[12:]) != 0 {
		return fail(3)
	}
	if r.Opcode == CreateObject {
		if r.ID != 0 {
			return fail(3)
		}
		r.ContextSize = size - 16
		copy(r.Context[:], in[16:])
	}
	return r, 0
}
