// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package main

import "testing"

func TestFunctionMACIsolation(t *testing.T) {
	host := [6]byte{2, 0, 0, 9, 0x50, 1}
	for _, manager := range []bool{false, true} {
		got, err := functionMAC(host, "", manager)
		want := host
		if manager {
			want[5] = 0x81
		}
		if err != nil || got != want {
			t.Fatalf("manager=%v got=%x err=%v", manager, got, err)
		}
		got, err = functionMAC(host, "02:00:00:09:60:01", manager)
		if manager {
			want = [6]byte{2, 0, 0, 9, 0x60, 1}
		}
		if err != nil || got != want {
			t.Fatalf("override manager=%v got=%x err=%v", manager, got, err)
		}
		for _, bad := range []string{"02:00:00:09:50:01", "01:00:00:00:00:01", "00:00:00:00:00:00", "bad", "02:00:00:00:00:00:00:01"} {
			if _, err := functionMAC(host, bad, manager); err == nil {
				t.Fatalf("accepted %q", bad)
			}
		}
	}
}

func TestFunctionPlane(t *testing.T) {
	for _, c := range []struct {
		port, planes string
		plane        uint8
		manager      bool
	}{
		{"host", "", 0, false}, {"dpu", "1", 0, true}, {"host", "2", 0, false}, {"dpu-b", "2", 1, true}, {"host-b", "2", 1, false},
	} {
		plane, manager, err := functionPlane(c.port, c.planes)
		if err != nil || plane != c.plane || manager != c.manager {
			t.Fatalf("%+v: %d %v %v", c, plane, manager, err)
		}
	}
	for _, c := range [][2]string{{"host-b", ""}, {"dpu-b", "1"}, {"host", "3"}, {"other", "2"}} {
		if _, _, err := functionPlane(c[0], c[1]); err == nil {
			t.Fatalf("accepted %v", c)
		}
	}
}
