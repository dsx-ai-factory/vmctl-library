// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dma

import (
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/protocol"
	"testing"
)

type forbiddenKeyDMA struct{ t *testing.T }

func (m forbiddenKeyDMA) Read(uint64, []byte) error {
	m.t.Fatal("extended key escaped to physical DMA")
	return nil
}
func (m forbiddenKeyDMA) Write(uint64, []byte) error {
	m.t.Fatal("extended key escaped to physical DMA")
	return nil
}
func TestExtendedMemoryModesNeverUsePhysicalDMA(t *testing.T) {
	ctx := make([]byte, 64)
	for name, value := range map[string]uint64{"pd": 7, "mkey_7_0": 9, "lr": 1, "lw": 1, "start_addr": 0x1000, "len": 4096} {
		protocol.Set(ctx, "mkc", name, value)
	}
	keys := Keys{Contexts: map[uint32][]byte{1: ctx}}
	if !keys.Allows(0x109, 7, false) {
		t.Fatal("physical baseline rejected")
	}
	for mode := uint64(4); mode < 32; mode++ {
		protocol.Set(ctx, "mkc", "access_mode_4_2", mode>>2)
		protocol.Set(ctx, "mkc", "access_mode_1_0", mode&3)
		for _, write := range []bool{false, true} {
			if keys.Allows(0x109, 7, write) || keys.Range(0x109, 7, 0x1000, 1, write) {
				t.Fatal("extended mode admitted", mode)
			}
			if ok, err := keys.Transfer(forbiddenKeyDMA{t}, 0x109, 7, 0x1000, make([]byte, 1), write); err != nil || ok {
				t.Fatal(mode, ok, err)
			}
		}
	}
}
