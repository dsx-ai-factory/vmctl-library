// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import "encoding/binary"

const PPCCRegister uint16 = 0x506e
const PPCCRegisterSize = 252

// EncodePPCC wraps the public mstflint PPCC layout in the public PCC user's
// command-channel admin request (21). Register DWORDs are big endian; the
// device program consumes little-endian DWORDs and zero-based port indexes.
// This codec neither stores parameters nor supplies an algorithm response.
func EncodePPCC(register []byte, token uint16) ([]byte, error) {
	return EncodePPCCPort(register, token, 0)
}

// EncodePPCCPort maps a function's local port one to its card port. The caller
// must establish card membership before forwarding a sibling's request.
func EncodePPCCPort(register []byte, token uint16, port uint8) ([]byte, error) {
	if len(register) != PPCCRegisterSize || token >= 1<<14 || port > 1 {
		return nil, ErrRange
	}
	first := binary.BigEndian.Uint32(register)
	// This adapter exposes one local Ethernet port and the RP application.
	if first & ^uint32(0x00ff00ff) != 0 || first>>16 != 1 {
		return nil, ErrRange
	}
	packet := make([]byte, 8+PPCCRegisterSize)
	binary.LittleEndian.PutUint16(packet, token)
	binary.LittleEndian.PutUint16(packet[2:], 21)
	for i := 0; i < PPCCRegisterSize; i += 4 {
		binary.LittleEndian.PutUint32(packet[8+i:], binary.BigEndian.Uint32(register[i:]))
	}
	binary.LittleEndian.PutUint32(packet[8:], first & ^uint32(0xff0000) | uint32(port)<<16)
	return packet, nil
}

// DecodePPCC requires an actual, matching command reply. The public handler
// returns a variable-length register prefix; unwritten trailing fields are zero.
// Its status byte is returned separately from transport/format errors.
func DecodePPCC(reply []byte, token uint16) ([]byte, byte, error) {
	return DecodePPCCPort(reply, token, 0)
}

// DecodePPCCPort checks the card port in the actual program reply and restores
// the requesting function's local-port numbering.
func DecodePPCCPort(reply []byte, token uint16, port uint8) ([]byte, byte, error) {
	if port > 1 || token >= 1<<14 || len(reply) < 8 || len(reply) > 8+PPCCRegisterSize || len(reply)%4 != 0 {
		return nil, 0, ErrRange
	}
	header := binary.LittleEndian.Uint32(reply)
	if header&0x00ffffff != uint32(token)|0x8000 || binary.LittleEndian.Uint32(reply[4:]) != 0 {
		return nil, 0, ErrPermission
	}
	if status := byte(header >> 24); status != 0 {
		return nil, status, nil
	}
	if len(reply) < 20 {
		return nil, 0, ErrRange
	}
	register := make([]byte, PPCCRegisterSize)
	for i := 8; i < len(reply); i += 4 {
		binary.BigEndian.PutUint32(register[i-8:], binary.LittleEndian.Uint32(reply[i:]))
	}
	first := binary.BigEndian.Uint32(register)
	if first&0x00ff0000 != uint32(port)<<16 {
		return nil, 0, ErrRange
	}
	binary.BigEndian.PutUint32(register, first & ^uint32(0xff0000) | 1<<16)
	return register, 0, nil
}
