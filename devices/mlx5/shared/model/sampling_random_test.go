// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/hws"
	"testing"
)

func TestPacketRandomMetadataAcrossWalksAndReplicas(t *testing.T) {
	var ctx [128]byte
	ctx[35], ctx[116], ctx[117] = 119, 255, 255
	m := new(Model)
	packet := &flowPacket{randomReady: true, randomNumber: 0x5a01}
	for i := 0; i < 3; i++ {
		_, match, _, err := m.walkPacketFlowResult(0, [512]byte{}, nil, packet)
		if err != nil {
			t.Fatal(err)
		}
		if match != ([512]byte{}) {
			t.Fatal("parser-private metadata leaked into returned match")
		}
		packet.prepareRandomNumber(&match)
		got, err := hws.SelectTag(&ctx, match, 4, nil, new(hws.TagCache))
		if err != nil || got[20] != 0x5a || got[21] != 1 {
			t.Fatalf("walk%d %x %v", i, got, err)
		}
		replica := *packet
		packet = &replica
	}
}

func TestIdenticalPacketsReceiveIndependentRandomMetadata(t *testing.T) {
	seen := make(map[uint16]bool)
	for i := 0; i < 64; i++ {
		p := flowPacket{frame: []byte{1, 2, 3}}
		var match [512]byte
		p.prepareRandomNumber(&match)
		if !p.randomReady {
			t.Fatal("random metadata uninitialized")
		}
		seen[p.randomNumber] = true
		old := match
		p.prepareRandomNumber(&match)
		if match != old {
			t.Fatal("same packet random value regenerated")
		}
	}
	if len(seen) < 2 {
		t.Fatal("random metadata is constant across packets")
	}
}
