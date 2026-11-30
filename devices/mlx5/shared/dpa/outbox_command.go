// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import "encoding/binary"

const (
	UARObject    uint16 = 0x4a
	OutboxObject uint16 = 0x2d
)

// OutboxCreate identifies the process and its actual DPA UAR object. This is
// distinct from the device ID selected by config_uar_extension (ECALL5).
type OutboxCreate struct {
	Owner        uint16
	Process, UAR uint32
	PCC          bool
}

func DecodeOutboxCreate(in []byte, outputSize int) (OutboxCreate, byte) {
	request, status := DecodeRequest(in, outputSize)
	if status != 0 {
		return OutboxCreate{}, status
	}
	if request.Kind != OutboxObject || request.Opcode != CreateObject {
		return OutboxCreate{}, 2
	}
	context := request.Context
	r := OutboxCreate{Owner: request.UID, Process: binary.BigEndian.Uint32(context[16:]), UAR: binary.BigEndian.Uint32(context[20:])}
	// Public flexio_outbox_attr.en_pcc is bit2; the adapter must implement
	// CC operations before admitting an outbox with PCC set.
	flags := binary.BigEndian.Uint32(context[24:])
	if flags != 3 && flags != 7 {
		return OutboxCreate{}, 3
	}
	r.PCC = flags&4 != 0
	clear(context[16:28])
	for _, b := range context {
		if b != 0 {
			return OutboxCreate{}, 3
		}
	}
	if r.Process == 0 || r.UAR == 0 {
		return OutboxCreate{}, 3
	}
	return r, 0
}
func DecodeUARCreate(in []byte, outputSize int) (owner uint16, process uint32, status byte) {
	request, status := DecodeRequest(in, outputSize)
	if status != 0 {
		return 0, 0, status
	}
	if request.Kind != UARObject || request.Opcode != CreateObject {
		return 0, 0, 2
	}
	context := request.Context
	process = binary.BigEndian.Uint32(context[20:])
	clear(context[20:24])
	for _, b := range context {
		if b != 0 {
			return 0, 0, 3
		}
	}
	if process == 0 {
		return 0, 0, 3
	}
	return request.UID, process, 0
}
