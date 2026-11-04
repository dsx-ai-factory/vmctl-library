// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package mlx5

import "testing"

func TestRegisterCommandStatusMapsRegisterStatuses(t *testing.T) {
	for register, want := range map[byte]byte{0: 0, 4: 0x2, 6: 0x2, 7: 0x3, 3: 0x3} {
		if got := registerCommandStatus(register); got != want {
			t.Errorf("register status %d: command status %#x, want %#x", register, got, want)
		}
	}
}
