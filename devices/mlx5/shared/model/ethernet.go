// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package model

import (
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/ethernet"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/limits"
)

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
