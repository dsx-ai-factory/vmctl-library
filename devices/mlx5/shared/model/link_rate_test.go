// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/rc"
	"testing"
	"time"
)

func TestConfiguredPortRate(t *testing.T) {
	m := new(Model)
	if m.portLineRateBPS() != 1000000000 {
		t.Fatal("legacy default rate changed")
	}
	for _, rate := range []uint32{0, 99, 101, 1000001} {
		if err := m.SetLinkRateMbps(rate); err != dpa.ErrRange {
			t.Fatal(rate, err)
		}
	}
	if err := m.SetLinkRateMbps(300000); err != nil {
		t.Fatal(err)
	}
	child := &Model{parent: m}
	if child.portLineRateBPS() != 300000000000 {
		t.Fatal("child rate differs")
	}
	in, out := make([]byte, 80), make([]byte, 80)
	set(in[16:], "ptys_reg", "local_port", 1)
	m.portRegister(0x5004, false, in, out)
	if out[0] != 0 || get(out[16:], "ptys_reg", "data_rate_oper") != 3000 || get(out[16:], "ptys_reg", "eth_proto_oper") != 0 {
		t.Fatal("inconsistent PTYS rate", out)
	}
	pacer, err := rc.NewPacer(m.portLineRateBPS())
	if err != nil {
		t.Fatal(err)
	}
	if err := pacer.SetReciprocal(4096); err != nil {
		t.Fatal(err)
	}
	if interval, err := pacer.Interval(1500); err != nil || interval != 40*time.Nanosecond {
		t.Fatal(interval, err)
	}
	m.initialized = true
	if err := m.SetLinkRateMbps(1000); err != dpa.ErrBusy || m.portLineRateBPS() != 300000000000 {
		t.Fatal("live rate changed", err)
	}
	m.resetResources()
	if m.portLineRateBPS() != 300000000000 {
		t.Fatal("reset lost attachment rate")
	}
}
