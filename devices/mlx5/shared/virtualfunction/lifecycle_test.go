// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package virtualfunction

import "testing"

func TestLifecycleKeepsCapacityInitializationAndAttachmentFences(t *testing.T) {
	for _, limit := range []uint16{32, 46, 63} {
		if ControlStatus(limit, limit, true, false, true, false) != 0 {
			t.Fatal("last slot rejected", limit)
		}
		if ControlStatus(limit+1, limit, true, false, true, false) != 3 || ControlStatus(0, limit, true, false, true, false) != 3 {
			t.Fatal("capacity fence lost", limit)
		}
		if ControlStatus(1, limit, false, false, true, false) != 4 || ControlStatus(1, limit, true, true, true, false) != 4 {
			t.Fatal("initialization/state fence lost")
		}
		if ControlStatus(1, limit, true, true, false, true) != 6 {
			t.Fatal("live attachment disabled")
		}
		if !CanOpen(limit-1, limit, true, false) || CanOpen(limit, limit, true, false) || CanOpen(0, limit, false, false) || CanOpen(0, limit, true, true) {
			t.Fatal("attachment gate lost")
		}
	}
}
