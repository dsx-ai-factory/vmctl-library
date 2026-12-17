// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"testing"
)

func TestPairedHostCounterReadsAndAuthority(t *testing.T) {
	host, _ := newTestModel(t)
	host.enabled, host.initialized = true, true
	manager, _ := newTestModel(t)
	manager.ConfigureFunction(true, true, 9, nil)
	manager.enabled, manager.initialized = true, true
	for class, mac := range [][6]byte{{2}, {1}, {255, 255, 255, 255, 255, 255}} {
		frame := make([]byte, 60+class)
		copy(frame, mac[:])
		for range class + 1 {
			host.counters.rx.record(frame)
		}
		host.counters.tx.record(frame)
	}
	// The manager's uplink statistics must never substitute for the paired PF.
	manager.counters.rx.class[0] = trafficCount{9999, 9999}
	manager.SetRemoteVport(host.LocalVport(), true)
	in := make([]byte, 32)
	in[8] = 0x80
	out := firmware(t, manager, 0x770, in, 528)
	if out[0] != 0 {
		t.Fatalf("paired host counters rejected: %x", out[0])
	}
	for class, offset := range []int{144, 176, 112} {
		want := [4]uint64{uint64(class + 1), uint64((class + 1) * (60 + class)), 1, uint64(60 + class)}
		for field, value := range want {
			if got := binary.BigEndian.Uint64(out[offset+field*8:]); got != value {
				t.Fatalf("class %d field %d: %d != %d", class, field, got, value)
			}
		}
	}
	for _, offset := range []int{9, 11, 24, 31} {
		bad := append([]byte(nil), in...)
		bad[offset] = 0x80
		if firmware(t, manager, 0x770, bad, 528)[0] != 3 {
			t.Fatalf("malformed or remote clear selector %d accepted", offset)
		}
	}
	if firmware(t, host, 0x770, in, 528)[0] != 3 {
		t.Fatal("host gained remote counter authority")
	}
	manager.SetRemoteVport(host.LocalVport(), false)
	if firmware(t, manager, 0x770, in, 528)[0] != 5 {
		t.Fatal("disconnected observation retained counters")
	}
	manager.SetRemoteVport(host.LocalVport(), true)
	manager.Reset()
	manager.enabled, manager.initialized = true, true
	if firmware(t, manager, 0x770, in, 528)[0] != 5 {
		t.Fatal("reset retained authenticated counters")
	}
}

func TestConfiguredHostIdentityBeforeGuestProbe(t *testing.T) {
	for plane := uint8(0); plane < 2; plane++ {
		m, _ := newTestModel(t)
		if err := m.ConfigurePlane(plane); err != nil {
			t.Fatal(err)
		}
		m.ConfigureFunction(true, true, 0x020000096001, nil)
		mac := [6]byte{2, 0, 0, 9, 0x60, 1 ^ plane<<6}
		if err := m.ConfigureHostMAC(mac); err != nil {
			t.Fatal(err)
		}
		for attempt := 0; attempt < 2; attempt++ {
			m.enabled, m.initialized = true, true
			in := make([]byte, 16)
			in[8] = 0x80
			out := firmware(t, m, 0x754, in, 272)
			if out[0] != 0 || string(out[262:268]) != string(mac[:]) {
				t.Fatalf("plane %d factory MAC absent before host probe", plane)
			}
			if get(out[16:], "nic_vport_context", "allowed_list_size") != 0 || m.remoteVportPresent {
				t.Fatal("factory identity fabricated live host state")
			}
			if firmware(t, m, 0x750, in, 16)[15]&0xf != 0 {
				t.Fatal("absent host reported operational")
			}
			if err := m.ConfigureHostMAC(mac); err == nil {
				t.Fatal("live factory identity changed")
			}
			m.Reset()
		}
	}
}
