// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/statistics"
	"github.com/NVIDIA/vmctl/pkg/device"
)

// SetPlaneUplink binds terminal sibling delivery for multi-plane CX9 devices.
func (m *Model) SetPlaneUplink(send func(uint8, []byte) device.SendResult) {
	if m.connectX9 && m.embedded {
		m.planeUplink = send
	}
}

// ReceivePlaneUplink sends a borrowed frame directly to this plane's wire.
// It must not enter the FDB again or apply the plane selection a second time.
func (m *Model) ReceivePlaneUplink(frame []byte) {
	if !m.enabled || !m.initialized || !m.connectX9 || !m.embedded || !m.eswitchManager || !m.uplinkAvailable() || transmitResult(m.managedUplink, frame) != device.SendQueued {
		m.stats.Add(statistics.SwitchUnavailable, 1)
	}
}
