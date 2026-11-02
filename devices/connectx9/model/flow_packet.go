// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package model

type flowPacket struct {
	flowTag   uint32
	registerB uint32
	frame     []byte
}
