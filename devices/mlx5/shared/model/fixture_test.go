// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package model

import (
	"encoding/binary"

	"github.com/NVIDIA/vmctl/devices/mlx5/shared/command"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/ethernet"
)

var xor = command.XOR
var checksum = ethernet.Checksum

func (m *Model) MSIXPending() uint64 { return m.MSIXPendingWord(0) }
func patternReviewChecksum(data []byte) uint16 {
	var sum uint64
	for i := 0; i < len(data); i += 2 {
		word := uint16(data[i]) << 8
		if i+1 < len(data) {
			word |= uint16(data[i+1])
		}
		sum += uint64(word)
	}
	for sum > 65535 {
		sum = (sum & 65535) + (sum >> 16)
	}
	return ^uint16(sum)
}

type allocationForwardLink struct{ sent int }

func (l *allocationForwardLink) TryTransmit([]byte) bool  { l.sent++; return true }
func (*allocationForwardLink) TryReceive() ([]byte, bool) { return nil, false }
func allocationTCPFrame(size int) []byte {
	frame := make([]byte, size)
	binary.BigEndian.PutUint16(frame[12:], 0x0800)
	frame[14], frame[22], frame[23] = 0x45, 64, 6
	binary.BigEndian.PutUint16(frame[16:], uint16(size-14))
	copy(frame[26:34], []byte{192, 0, 2, 1, 198, 51, 100, 2})
	frame[46], frame[47] = 0x50, 0x19
	for i := 54; i < size; i++ {
		frame[i] = byte(i)
	}
	checksumPacket(frame, 0xc0)
	return frame
}
