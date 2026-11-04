// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"encoding/binary"
	"fmt"
	"testing"
)

func TestKernelReceiveResourcesShareDriverNamespace(t *testing.T) {
	for _, reverse := range []bool{false, true} {
		t.Run(fmt.Sprint(reverse), func(t *testing.T) {
			m, _, _ := packetFixture(t)
			xrcd := mustCommand(t, m, 0x80e, make([]byte, 16))
			xrc := make([]byte, 280)
			xrc[16] = 1
			binary.BigEndian.PutUint32(xrc[20:24], 1<<24|xrcd)
			binary.BigEndian.PutUint32(xrc[24:28], 1)
			binary.BigEndian.PutUint32(xrc[40:44], 1)
			binary.BigEndian.PutUint64(xrc[56:64], 0x30080)
			binary.BigEndian.PutUint64(xrc[272:], 0x70000)
			rmp := make([]byte, 280)
			for name, value := range map[string]uint64{"log_wq_sz": 1, "log_wq_stride": 5, "pd": 1, "dbr_addr": 0x30090} {
				set(rmp[80:], "wq", name, value)
			}
			rmp[33] = 0x10
			binary.BigEndian.PutUint64(rmp[272:], 0x71000)
			kinds, inputs := []uint16{0x705, 0x90c}, [][]byte{xrc, rmp}
			if reverse {
				kinds[0], kinds[1] = kinds[1], kinds[0]
				inputs[0], inputs[1] = inputs[1], inputs[0]
			}
			ids := []uint32{mustCommand(t, m, kinds[0], inputs[0]), mustCommand(t, m, kinds[1], inputs[1])}
			if ids[0] == ids[1] {
				t.Fatal("XRC SRQ and RMP replace one another in the driver's shared SRQ table")
			}
			for i, kind := range kinds {
				if out := firmware(t, m, kind, inputs[i], 16); out[0] != 0xf {
					t.Fatalf("reserved receive capacity exceeded: %x", out)
				}
			}
			for i, kind := range kinds {
				free := make([]byte, 16)
				binary.BigEndian.PutUint32(free[8:], ids[i])
				destroy := uint16(0x706)
				if kind == 0x90c {
					destroy = 0x90e
				}
				mustCommand(t, m, destroy, free)
				if m.objects[resourceKey{kind, ids[i]}] != nil {
					t.Fatal("driver removal retained a reserved receive resource")
				}
			}
			// A fresh driver lifetime can allocate both numbers again.
			if first, second := mustCommand(t, m, kinds[0], inputs[0]), mustCommand(t, m, kinds[1], inputs[1]); first == second {
				t.Fatal("driver rebind produced colliding receive numbers")
			}
		})
	}
}
