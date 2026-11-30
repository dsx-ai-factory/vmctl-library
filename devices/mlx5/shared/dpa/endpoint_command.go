// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import "encoding/binary"

// EndpointQPCreate is the public DOCA RC responder identity with neither an SQ
// nor an RQ. Its registered UMEM/DBR still belong to the caller; it cannot consume
// a host SEND WQE or receive a SEND into an invented work queue.
type EndpointQPCreate struct {
	Owner                           uint16
	PD, UAR, Memory, DoorbellMemory uint32
	Offset, DoorbellOffset          uint64
}

func DecodeEndpointQPCreate(in []byte, outputSize int) (EndpointQPCreate, byte) {
	if len(in) != 464 {
		return EndpointQPCreate{}, 0x50
	}
	if outputSize < 16 {
		return EndpointQPCreate{}, 0x51
	}
	if binary.BigEndian.Uint16(in) != 0x500 {
		return EndpointQPCreate{}, 2
	}
	r := EndpointQPCreate{binary.BigEndian.Uint16(in[2:]), binary.BigEndian.Uint32(in[28:]), binary.BigEndian.Uint32(in[36:]), binary.BigEndian.Uint32(in[264:]), binary.BigEndian.Uint32(in[252:]), binary.BigEndian.Uint64(in[256:]), binary.BigEndian.Uint64(in[184:])}
	if in[26] != 0x18 || in[34] != 0x80 || in[196] != 3 || in[232] != 0x10 || in[268] != 0x80 {
		return EndpointQPCreate{}, 2
	}
	if r.PD > 0xffffff || r.UAR > 0xffffff || r.Memory == 0 || r.DoorbellMemory == 0 || r.Offset&7 != 0 || r.DoorbellOffset&7 != 0 {
		return EndpointQPCreate{}, 3
	}
	clean := append([]byte(nil), in...)
	clear(clean[:4])
	clean[26] = 0
	clean[34] = 0
	clean[196] = 0
	clean[232] = 0
	clean[268] = 0
	clear(clean[28:32])
	clear(clean[36:40])
	clear(clean[184:192])
	clear(clean[252:268])
	for _, b := range clean {
		if b != 0 {
			return EndpointQPCreate{}, 2
		}
	}
	return r, 0
}
