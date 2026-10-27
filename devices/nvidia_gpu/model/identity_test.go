// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"regexp"
	"testing"
)

func parameters(values map[string]string) func(string) (string, bool) {
	return func(name string) (string, bool) {
		value, ok := values[name]
		return value, ok
	}
}

func TestParseTrayDefaults(t *testing.T) {
	tray, err := ParseTray(parameters(nil))
	if err != nil {
		t.Fatal(err)
	}
	want := Tray{ChassisSerial: "NVSIMCHASSIS0", SlotNumber: 1, TrayIndex: 0, HostID: 1}
	if tray != want {
		t.Fatalf("ParseTray() = %+v, want %+v", tray, want)
	}
}

func TestParseTrayParameters(t *testing.T) {
	tray, err := ParseTray(parameters(map[string]string{
		"chassis_serial": "1822725100200", "slot_number": "21", "tray_index": "11", "host_id": "2",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if tray != (Tray{ChassisSerial: "1822725100200", SlotNumber: 21, TrayIndex: 11, HostID: 2}) {
		t.Fatalf("ParseTray() = %+v", tray)
	}
}

func TestParseTrayRejectsInvalidParameters(t *testing.T) {
	for _, tt := range []struct {
		name   string
		values map[string]string
		want   string
	}{
		{"slot out of range", map[string]string{"slot_number": "256"},
			"invalid GPU tray parameter\n  parameter: slot_number\n  expected: an integer from 0 to 255\n  actual: \"256\""},
		{"tray not a number", map[string]string{"tray_index": "one"},
			"invalid GPU tray parameter\n  parameter: tray_index\n  expected: an integer from 0 to 255\n  actual: \"one\""},
		{"empty chassis serial", map[string]string{"chassis_serial": ""},
			"invalid GPU tray parameter\n  parameter: chassis_serial\n  expected: 1 to 13 characters\n  actual: \"\""},
		// nvidia-smi reports a 14-character serial cut to 13, so NICo would
		// see a different chassis than the switch inventory names.
		{"chassis serial longer than nvidia-smi reports", map[string]string{"chassis_serial": "NVLOCAL-RACK-1"},
			"invalid GPU tray parameter\n  parameter: chassis_serial\n  expected: 1 to 13 characters\n  actual: \"NVLOCAL-RACK-1\""},
		{"chassis serial with a space", map[string]string{"chassis_serial": "RACK 1"},
			"invalid GPU tray parameter\n  parameter: chassis_serial\n  expected: printable ASCII without spaces\n  actual: \"RACK 1\""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseTray(parameters(tt.values))
			if err == nil || err.Error() != tt.want {
				t.Fatalf("ParseTray() error = %v, want %q", err, tt.want)
			}
		})
	}
}

var uuidPattern = regexp.MustCompile(`^GPU-[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func TestTrayGPUIdentity(t *testing.T) {
	seen := map[string]bool{}
	guids := map[uint64]bool{}
	for _, tray := range []Tray{testTray, {ChassisSerial: testTray.ChassisSerial, SlotNumber: 22, TrayIndex: 12, HostID: 1}} {
		for index := uint32(0); index < GPUs; index++ {
			gpu, err := tray.GPU(index)
			if err != nil {
				t.Fatal(err)
			}
			if gpu.ModuleID != uint8(index+1) {
				t.Fatalf("GPU %d module id = %d, want %d", index, gpu.ModuleID, index+1)
			}
			if !uuidPattern.MatchString(gpu.UUID) {
				t.Fatalf("GPU %d UUID %q is not an NVML GPU UUID", index, gpu.UUID)
			}
			if seen[gpu.UUID] || guids[gpu.FabricGUID] {
				t.Fatalf("GPU %d of %+v repeats an identity: %+v", index, tray, gpu)
			}
			seen[gpu.UUID], guids[gpu.FabricGUID] = true, true
			again, _ := tray.GPU(index)
			if again != gpu {
				t.Fatalf("GPU %d identity is not stable: %+v then %+v", index, gpu, again)
			}
		}
	}
}

// The fabric GUID must equal what the guest's mock NVML reports for the same
// UUID; this value was read back from nvidia-smi in a VM.
func TestFabricGUIDMatchesMockNVML(t *testing.T) {
	if got := FabricGUID("GPU-b200b200-0000-0000-0000-000000000000"); got != 0x617befaae11e6abc {
		t.Fatalf("FabricGUID() = %#x, want 0x617befaae11e6abc", got)
	}
}
