// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"github.com/nvidia-dev/vmctl/devices/bf3/internal/limits"
	"github.com/nvidia-dev/vmctl/shared/mlx5/ethernet"
)

var packetHeaders = ethernet.Headers
var checksum = ethernet.Checksum
var receiveChecksum = ethernet.ReceiveChecksum
var checksumPacket = ethernet.ChecksumPacket

func segmentTCP(frame []byte, mss int) ([][]byte, bool) {
	return ethernet.SegmentTCP(frame, mss, limits.MaxFrame)
}
func (sq *nicObject) segmentTCP(frame []byte, mss int) ([][]byte, bool) {
	var ok bool
	sq.txSegments, sq.txFrames, ok = ethernet.SegmentTCPInto(frame, mss, sq.txSegments, sq.txFrames, limits.MaxFrame)
	if !ok {
		return nil, false
	}
	return sq.txFrames, true
}
