//go:build !connectx9

// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"testing"
)

func TestRemoteGeneralCapabilities(t *testing.T) {
	host, _ := newTestModel(t)
	// The host slot is the PF behind the DPU, as the BF4 device configures it.
	host.ConfigureFunction(false, true, 9, nil)
	host.enabled = true
	set(host.caps[:], "cmd_hca_cap", "log_max_qp", 5)
	manager, _ := newTestModel(t)
	manager.ConfigureFunction(true, true, 9, func(bool) {})
	manager.enabled = true
	manager.userContexts[7] = true
	in := make([]byte, 16)
	in[3], in[8], in[7] = 7, 0x80, 1
	if out := firmware(t, manager, 0x100, in, 4112); out[0] != 5 {
		t.Fatal("absent host", out[0])
	}
	manager.SetRemoteVport(host.LocalVport(), true)
	for _, mod := range []byte{0, 1, 0x40, 0x41} {
		in[7] = mod
		out := firmware(t, manager, 0x100, in, 4112)
		local := make([]byte, 16)
		local[7] = mod
		expected := firmware(t, host, 0x100, local, 4112)
		if out[0] != 0 || !bytes.Equal(out, expected) {
			t.Fatal("not host capabilities", mod, out[0])
		}
		if mod < 2 && get(out[16:], "cmd_hca_cap", "vhca_id") == get(manager.caps[:], "cmd_hca_cap", "vhca_id") {
			t.Fatal("manager identity leaked")
		}
	}
	in[7] = 1
	// A new host observation replaces current caps without changing maximum caps.
	proposed := make([]byte, 4112)
	copy(proposed[16:], host.caps[:])
	set(proposed[16:], "cmd_hca_cap", "log_max_qp", 4)
	if out := firmware(t, host, 0x109, proposed, 16); out[0] != 0 {
		t.Fatal("host SET_HCA_CAP rejected", out[0])
	}
	manager.SetRemoteVport(host.LocalVport(), true)
	out := firmware(t, manager, 0x100, in, 4112)
	if get(out[16:], "cmd_hca_cap", "log_max_qp") != 4 {
		t.Fatal("stale current capabilities")
	}
	for _, index := range []int{4, 8, 9, 11, 12} {
		bad := bytes.Clone(in)
		bad[index] |= 1
		if out := firmware(t, manager, 0x100, bad, 4112); out[0] != 3 {
			t.Fatal("bad selector", index, out[0])
		}
	}
	in[7] = 8
	if out := firmware(t, manager, 0x100, in, 4112); out[0] != 2 {
		t.Fatal("invented remote capability group")
	}
	in[7] = 1
	host.userContexts[7] = true
	if out := firmware(t, host, 0x100, in, 4112); out[0] != 3 {
		t.Fatal("host gained remote authority")
	}
	host.enabled = false
	manager.SetRemoteVport(host.LocalVport(), true)
	if out := firmware(t, manager, 0x100, in, 4112); out[0] != 4 {
		t.Fatal("disabled host reported valid")
	}
	manager.SetRemoteVport(host.LocalVport(), false)
	if out := firmware(t, manager, 0x100, in, 4112); out[0] != 5 {
		t.Fatal("stale disconnected capability")
	}
}

func TestRemoteGeneral2UsesObservationAndAvailability(t *testing.T) {
	host, _ := newTestModel(t)
	host.enabled = true
	manager, _ := newTestModel(t)
	manager.embedded, manager.enabled = true, true
	in := make([]byte, 16)
	in[8], in[7] = 0x80, 0x40
	v := host.LocalVport()
	// Distinct sentinel bytes verify the query consumes the observation rather
	// than returning the manager's local profile.
	v.CurrentCaps2[16] = 0x80
	v.MaximumCaps2[255] = 0xa5
	manager.SetRemoteVport(v, true)
	out := firmware(t, manager, 0x100, in, 4112)
	configured := manager.general2Caps()
	if out[0] != 0 || !bytes.Equal(out[16:272], configured[:]) || !allZero(out[272:]) {
		t.Fatal("maximum must describe configured slot, not observation")
	}
	in[7] = 0x41
	out = firmware(t, manager, 0x100, in, 4112)
	if out[0] != 0 || !bytes.Equal(out[16:272], v.CurrentCaps2[:]) {
		t.Fatal("current observation lost")
	}
	set(v.MaximumCaps[:], "cmd_hca_cap", "hca_cap_2", 0)
	manager.SetRemoteVport(v, true)
	if firmware(t, manager, 0x100, in, 4112)[0] != 2 {
		t.Fatal("unadvertised group accepted")
	}
	v.CapsValid = false
	manager.SetRemoteVport(v, true)
	if firmware(t, manager, 0x100, in, 4112)[0] != 4 {
		t.Fatal("disabled host")
	}
	manager.SetRemoteVport(v, false)
	if firmware(t, manager, 0x100, in, 4112)[0] != 5 {
		t.Fatal("absent host")
	}
	manager.embedded = false
	if firmware(t, manager, 0x100, in, 4112)[0] != 3 {
		t.Fatal("host remote access")
	}
}

func TestHostMaximumCapabilitiesBeforeBootAndAcrossDisconnect(t *testing.T) {
	manager, _ := newTestModel(t)
	manager.ConfigureFunction(true, true, 9, func(bool) {})
	manager.enabled = true
	host, _ := newTestModel(t)
	host.ConfigureFunction(false, true, 9, nil)
	host.enabled = true
	for _, mod := range []byte{0, 0x40} {
		local := make([]byte, 16)
		local[7] = mod
		expected := firmware(t, host, 0x100, local, 4112)
		remote := bytes.Clone(local)
		remote[8] = 0x80
		for _, state := range []string{"never booted", "disabled", "enabled", "disconnected", "reset"} {
			switch state {
			case "disabled":
				host.enabled = false
				manager.SetRemoteVport(host.LocalVport(), true)
			case "enabled":
				host.enabled = true
				manager.SetRemoteVport(host.LocalVport(), true)
			case "disconnected":
				manager.SetRemoteVport(host.LocalVport(), false)
			case "reset":
				manager.Reset()
				manager.enabled = true
			}
			out := firmware(t, manager, 0x100, remote, 4112)
			if !bytes.Equal(out, expected) {
				t.Fatal("unstable slot maximum", mod, state, out[0])
			}
			remote[7] = mod | 1
			current := firmware(t, manager, 0x100, remote, 4112)
			want := byte(5)
			if state == "disabled" {
				want = 4
			}
			if state == "enabled" {
				want = 0
			}
			if current[0] != want {
				t.Fatal("current availability", mod, state, current[0])
			}
			remote[7] = mod
		}
	}
}
