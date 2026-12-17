// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package model

import (
	"strings"
	"testing"
)

var testTray = Tray{ChassisSerial: "1822725100200", SlotNumber: 21, TrayIndex: 11, HostID: 1}

func readString(r *Registers, offset, width uint64) string {
	var b strings.Builder
	for i := uint64(0); i < width; i++ {
		c := byte(r.Read(offset+i, 1))
		if c == 0 {
			break
		}
		b.WriteByte(c)
	}
	return b.String()
}

func TestRegistersReadIdentity(t *testing.T) {
	r, err := NewRegisters(testTray, 3, NewFabric(), NewHealth())
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name   string
		offset uint64
		size   uint32
		want   uint64
	}{
		{"magic", RegMagic, 4, uint64(Magic)},
		{"abi", RegABI, 4, uint64(ABI)},
		{"index", RegGPUIndex, 4, 3},
		{"module id", RegModuleID, 4, 4},
		{"slot number", RegSlotNumber, 4, 21},
		{"tray index", RegTrayIndex, 4, 11},
		{"host id", RegHostID, 4, 1},
		{"magic and abi as one quad word", RegMagic, 8, uint64(ABI)<<32 | uint64(Magic)},
		{"magic low byte", RegMagic, 1, 0x4e},
		{"unaligned halfword across magic and abi", 3, 2, 0x0331},
		{"features", RegFeatures, 4, uint64(FeatureHealth)},
		{"fabric state before the switch speaks", RegFabricState, 4, uint64(FabricNotStarted)},
		{"clique before the switch speaks", RegCliqueID, 4, 0},
		{"fabric generation before the switch speaks", RegFabricGeneration, 4, 0},
		{"health without a fault", RegHealth, 4, uint64(HealthOK)},
		{"health generation without a fault", RegHealthGeneration, 4, 0},
		{"past the block", registerBlock, 4, 0},
		{"last byte of the bar", 16<<20 - 1, 1, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := r.Read(tt.offset, tt.size); got != tt.want {
				t.Fatalf("Read(%#x, %d) = %#x, want %#x", tt.offset, tt.size, got, tt.want)
			}
		})
	}
	gpu, err := testTray.GPU(3)
	if err != nil {
		t.Fatal(err)
	}
	if got := readString(r, RegUUID, UUIDField); got != gpu.UUID {
		t.Fatalf("UUID register = %q, want %q", got, gpu.UUID)
	}
	if got := readString(r, RegChassisSerial, identityBlock-RegChassisSerial); got != testTray.ChassisSerial {
		t.Fatalf("chassis serial register = %q, want %q", got, testTray.ChassisSerial)
	}
}

// Both strings keep a terminating NUL within their fields, so the guest
// driver can read each as a C string of bounded length.
func TestRegistersStringsAreTerminated(t *testing.T) {
	tray := Tray{ChassisSerial: strings.Repeat("9", ChassisSerialMax)}
	r, err := NewRegisters(tray, 0, NewFabric(), NewHealth())
	if err != nil {
		t.Fatal(err)
	}
	if got := r.Read(identityBlock-1, 1); got != 0 {
		t.Fatalf("last chassis serial byte = %#x, want NUL", got)
	}
	if got := r.Read(RegChassisSerial-1, 1); got != 0 {
		t.Fatalf("last UUID byte = %#x, want NUL", got)
	}
}

func TestNewRegistersRejectsIndexOutsideTray(t *testing.T) {
	_, err := NewRegisters(testTray, GPUs, NewFabric(), NewHealth())
	want := "GPU index out of range\n  expected: 0 to 3\n  actual: 4"
	if err == nil || err.Error() != want {
		t.Fatalf("NewRegisters(%d) error = %v, want %q", GPUs, err, want)
	}
}

func TestRegistersReportFabricChanges(t *testing.T) {
	fabric := NewFabric()
	r, err := NewRegisters(testTray, 0, fabric, NewHealth())
	if err != nil {
		t.Fatal(err)
	}
	uuid := [16]byte{0x00, 0x11, 0x22, 0x33, 0x44, 0x55, 0x66, 0x77, 0x88, 0x99, 0xaa, 0xbb, 0xcc, 0xdd, 0xee, 0xff}
	if !fabric.Apply(FabricInfo{State: FabricCompleted, CliqueID: 32766, ClusterUUID: uuid}) {
		t.Fatal("a new state was not a change")
	}
	if fabric.Apply(FabricInfo{State: FabricCompleted, CliqueID: 32766, ClusterUUID: uuid}) {
		t.Fatal("the same state again was a change")
	}
	for _, tt := range []struct {
		name   string
		offset uint64
		size   uint32
		want   uint64
	}{
		{"state", RegFabricState, 4, uint64(FabricCompleted)},
		{"clique", RegCliqueID, 4, 32766},
		{"generation counts changes only", RegFabricGeneration, 4, 1},
		// Read as little-endian quad words, the network-order bytes 00 11 ...
		{"cluster UUID first bytes", RegClusterUUID, 8, 0x7766554433221100},
		{"cluster UUID last bytes", RegClusterUUID + 8, 8, 0xffeeddccbbaa9988},
	} {
		if got := r.Read(tt.offset, tt.size); got != tt.want {
			t.Fatalf("%s: Read(%#x) = %#x, want %#x", tt.name, tt.offset, got, tt.want)
		}
	}
}

func TestRegistersReportHealthChanges(t *testing.T) {
	fabric, health := NewFabric(), NewHealth()
	r, err := NewRegisters(testTray, 1, fabric, health)
	if err != nil {
		t.Fatal(err)
	}
	if !health.Set(true) {
		t.Fatal("a fault was not a change")
	}
	if health.Set(true) {
		t.Fatal("the same fault again was a change")
	}
	if got := r.Read(RegHealth, 4); got != uint64(HealthFailed) {
		t.Fatalf("health with a fault = %d, want %d", got, HealthFailed)
	}
	if got := r.Read(RegHealthGeneration, 4); got != 1 {
		t.Fatalf("health generation after one fault = %d, want 1", got)
	}
	// Health and generation as one quad word, as a wide guest read sees them.
	if got := r.Read(RegHealth, 8); got != 1<<32|uint64(HealthFailed) {
		t.Fatalf("health quad word = %#x", got)
	}
	if got := r.Read(RegFabricGeneration, 4); got != 0 {
		t.Fatalf("a fault changed the fabric generation to %d", got)
	}
	if !health.Set(false) {
		t.Fatal("clearing the fault was not a change")
	}
	if got := r.Read(RegHealth, 4); got != uint64(HealthOK) {
		t.Fatalf("health after clearing = %d, want %d", got, HealthOK)
	}
	if got := r.Read(RegHealthGeneration, 4); got != 2 {
		t.Fatalf("health generation after fail and clear = %d, want 2", got)
	}
	// A fabric change leaves the health block alone.
	fabric.Apply(FabricInfo{State: FabricCompleted, CliqueID: 7})
	if got := r.Read(RegHealthGeneration, 4); got != 2 {
		t.Fatalf("a fabric change moved the health generation to %d", got)
	}
}
