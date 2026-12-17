// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package model

import (
	"encoding/hex"
	"strings"
	"testing"
)

// release010Block is the register block of release 0.1.0 for GPU 3 of
// testTray, before the switch has spoken, as that release's model produced
// it. Everything after it read zero.
var release010Block = mustHex(
	"4e564731030000000300000004000000" + // magic, ABI, GPU index, module ID
		"150000000b0000000100000000000000" + // slot, tray index, host ID, reserved
		"4750552d63393337316461652d613335" + // UUID
		"652d613063352d373736652d37353437" +
		"38366538363665630000000000000000" +
		"31383232373235313030323030000000" + // chassis serial
		"01000000000000000000000000000000" + // fabric state, clique, generation
		"00000000000000000000000000000000") // cluster UUID

func mustHex(s string) []byte {
	b, err := hex.DecodeString(s)
	if err != nil {
		panic(err)
	}
	return b
}

type registerRead func(offset uint64, size uint32) uint64

// release010Device reads as a device of release 0.1.0 does.
func release010Device(offset uint64, size uint32) uint64 {
	var value uint64
	for i := uint64(0); i < uint64(size) && i < 8; i++ {
		if at := offset + i; at < uint64(len(release010Block)) {
			value |= uint64(release010Block[at]) << (8 * i)
		}
	}
	return value
}

// stubBinds is the check both the 0.1.0 and the current guest stub driver
// make before binding a function (guest/kmod/nvidia.c).
func stubBinds(read registerRead) bool {
	return read(RegMagic, 4) == uint64(Magic) && read(RegABI, 4) == 3
}

// stubHealth is how the current guest stub driver reads health: the health
// block only when the features word announces it. present is whether the
// driver shows a health attribute.
func stubHealth(read registerRead) (health string, present bool) {
	if uint32(read(RegFeatures, 4))&FeatureHealth == 0 {
		return "", false
	}
	if read(RegHealth, 4) == uint64(HealthOK) {
		return "ok", true
	}
	return "failed", true
}

// The 0.1.0 stub driver reads the magic, the ABI, the identity fields and
// the fabric block, and never the reserved word that is now the features
// word. All of those must read on this device exactly as on a 0.1.0 device,
// with or without a fault.
func TestRelease010StubBindsCurrentDevice(t *testing.T) {
	for _, failed := range []bool{false, true} {
		health := NewHealth()
		health.Set(failed)
		r, err := NewRegisters(testTray, 3, NewFabric(), health)
		if err != nil {
			t.Fatal(err)
		}
		if !stubBinds(r.Read) {
			t.Fatalf("failed=%v: the 0.1.0 stub driver would not bind: magic %#x, ABI %d", failed, r.Read(RegMagic, 4), r.Read(RegABI, 4))
		}
		for offset := uint64(0); offset < uint64(len(release010Block)); offset++ {
			if offset >= RegFeatures && offset < RegFeatures+4 {
				continue
			}
			if got, want := byte(r.Read(offset, 1)), release010Block[offset]; got != want {
				t.Fatalf("failed=%v: byte %#x = %#02x, release 0.1.0 has %#02x", failed, offset, got, want)
			}
		}
	}
}

// On a 0.1.0 device the current stub driver binds and finds no health block.
// It must never report such a GPU as failed.
func TestCurrentStubOnRelease010DeviceHasNoHealth(t *testing.T) {
	if !stubBinds(release010Device) {
		t.Fatal("the current stub driver would not bind a 0.1.0 device")
	}
	if health, present := stubHealth(release010Device); present {
		t.Fatalf("a 0.1.0 device reported health %q", health)
	}
	if got := release010Device(RegFeatures, 4); got != 0 {
		t.Fatalf("0.1.0 features word = %#x, want 0", got)
	}
	// Even a driver that read the health block anyway would not see a fault.
	if got := release010Device(RegHealth, 8); got != 0 {
		t.Fatalf("0.1.0 device reads %#x in the health block, want 0", got)
	}
}

func TestCurrentStubOnCurrentDeviceFollowsHealth(t *testing.T) {
	health := NewHealth()
	r, err := NewRegisters(testTray, 3, NewFabric(), health)
	if err != nil {
		t.Fatal(err)
	}
	if !stubBinds(r.Read) {
		t.Fatal("the current stub driver would not bind the current device")
	}
	for _, tt := range []struct {
		failed bool
		want   string
	}{{false, "ok"}, {true, "failed"}, {false, "ok"}} {
		health.Set(tt.failed)
		got, present := stubHealth(r.Read)
		if !present || got != tt.want {
			t.Fatalf("failed=%v: health %q, present %v; want %q", tt.failed, got, present, tt.want)
		}
	}
	// The identity strings of the golden block are this tray's, so the
	// comparison above is against the same GPU.
	gpu, err := testTray.GPU(3)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimRight(string(release010Block[RegUUID:RegChassisSerial]), "\x00"); got != gpu.UUID {
		t.Fatalf("golden UUID %q is not GPU 3 of the test tray (%q)", got, gpu.UUID)
	}
}
