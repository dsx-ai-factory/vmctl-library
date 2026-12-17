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
		{"host", "", 0, false}, {"ecpf", "1", 0, true}, {"host", "2", 0, false}, {"ecpf1", "2", 1, true}, {"host1", "2", 1, false},
	} {
		plane, manager, err := functionPlane(c.port, c.planes)
		if err != nil || plane != c.plane || manager != c.manager {
			t.Fatalf("%+v: %d %v %v", c, plane, manager, err)
		}
	}
	for _, c := range [][2]string{{"host1", ""}, {"ecpf1", "1"}, {"host", "3"}, {"other", "2"}} {
		if _, _, err := functionPlane(c[0], c[1]); err == nil {
			t.Fatalf("accepted %v", c)
		}
	}
}

func TestFourPlaneMACIsolation(t *testing.T) {
	host := [6]byte{2, 0x60, 1, 0, 0, 0x10}
	if err := validatePlaneMACs(host, "", "4"); err != nil {
		t.Fatal(err)
	}
	for _, override := range []string{"02:60:01:00:00:50", "02:60:01:00:80:10", "02:60:01:00:80:50"} {
		if err := validatePlaneMACs(host, override, "4"); err == nil {
			t.Fatalf("accepted colliding override %s", override)
		}
	}
	for _, port := range []string{"host2", "ecpf2", "host3", "ecpf3"} {
		plane, manager, err := functionPlane(port, "4")
		if err != nil || plane < 2 || plane > 3 || manager != (port[0] == 'e') {
			t.Fatalf("%s: %d %v %v", port, plane, manager, err)
		}
		if _, _, err := functionPlane(port, "2"); err == nil {
			t.Fatalf("enabled %s with two planes", port)
		}
	}
	if planeMAC(host, 0) != host || planeMAC(host, 1)[5] != 0x50 {
		t.Fatal("changed existing identities")
	}
}
