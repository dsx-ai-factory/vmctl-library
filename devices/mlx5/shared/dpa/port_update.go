// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import "encoding/binary"

// EncodePCCPortUpdate encodes command 17 of the public PCC application's
// command channel. The adapter must derive enabled and speed from its actual
// port state and deliver this message through the owned command RQ. Encoding
// does not change the program's state or acknowledge the request.
//
// The public handler consumes the card-port index at byte 20, speed in Gbit/s
// at byte 24, and flags at byte 28 (bit 0 enabled, bit 5 speed changed).
func EncodePCCPortUpdate(token uint16, port uint8, speedGbps uint32, enabled bool) ([]byte, error) {
	if token >= 1<<14 || port > 1 || speedGbps == 0 {
		return nil, ErrRange
	}
	packet := make([]byte, 32)
	binary.LittleEndian.PutUint16(packet, token)
	binary.LittleEndian.PutUint16(packet[2:], 17)
	binary.LittleEndian.PutUint32(packet[20:], uint32(port))
	binary.LittleEndian.PutUint32(packet[24:], speedGbps)
	flags := uint32(1 << 5)
	if enabled {
		flags |= 1
	}
	binary.LittleEndian.PutUint32(packet[28:], flags)
	return packet, nil
}
