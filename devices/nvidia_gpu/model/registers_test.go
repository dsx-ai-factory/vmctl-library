// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package model

import "testing"

func TestRegistersReadIdentity(t *testing.T) {
	r, err := NewRegisters(3)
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
		{"magic and abi as one quad word", RegMagic, 8, uint64(ABI)<<32 | uint64(Magic)},
		{"magic low byte", RegMagic, 1, 0x4e},
		{"unaligned halfword across magic and abi", 3, 2, 0x0131},
		{"past the block", 0x0c, 4, 0},
		{"last byte of the bar", 4095, 1, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := r.Read(tt.offset, tt.size); got != tt.want {
				t.Fatalf("Read(%#x, %d) = %#x, want %#x", tt.offset, tt.size, got, tt.want)
			}
		})
	}
}

func TestNewRegistersRejectsIndexOutsideTray(t *testing.T) {
	_, err := NewRegisters(GPUs)
	want := "GPU index out of range\n  expected: 0 to 3\n  actual: 4"
	if err == nil || err.Error() != want {
		t.Fatalf("NewRegisters(%d) error = %v, want %q", GPUs, err, want)
	}
}
