// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package profiling

import "testing"

func TestParameterContract(t *testing.T) {
	for _, tc := range []struct {
		value               string
		configured, enabled bool
	}{{"", false, false}, {"false", true, false}, {"true", true, true}} {
		got, err := Enabled(tc.value, tc.configured)
		if err != nil || got != tc.enabled {
			t.Fatalf("%+v: %v %v", tc, got, err)
		}
	}
	for _, v := range []string{"", "yes", "1"} {
		if _, err := Enabled(v, true); err == nil {
			t.Fatalf("accepted %q", v)
		}
	}
}
