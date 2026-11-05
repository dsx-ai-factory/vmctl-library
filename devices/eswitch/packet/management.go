// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package packet

// ManagementMessageMagic identifies the shared register-access channel. The
// device adapter owns its payload, authorization, and persistent configuration.
const ManagementMessageMagic = "MLX5REG1"

// IsManagementMessage selects the channel without interpreting its payload.
func IsManagementMessage(data []byte) bool {
	return len(data) >= len(ManagementMessageMagic) && string(data[:len(ManagementMessageMagic)]) == ManagementMessageMagic
}
