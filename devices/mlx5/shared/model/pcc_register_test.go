// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
	"testing"
)

func TestPCCControlEndpointOwnership(t *testing.T) {
	m := &Model{userContexts: map[uint16]bool{7: true}, rdmaQPs: map[uint32]*rdmaQP{}}
	c := &dpa.ControlChannel{}
	register := make([]byte, dpa.PPCCRegisterSize)
	binary.BigEndian.PutUint32(register, 1<<16|6)
	if _, err := c.Begin(register); err != nil {
		t.Fatal(err)
	}
	host := &rdmaQP{hostEndpoint: true, dpaOwner: 7, state: 3, localPeer: 2, control: c}
	peer := &rdmaQP{dpaOwner: 7, state: 3, localPeer: 1}
	m.rdmaQPs[1], m.rdmaQPs[2] = host, peer
	reply := make([]byte, 20)
	binary.LittleEndian.PutUint32(reply, 0x8000)
	for _, tc := range []struct {
		owner  uint16
		sender uint32
	}{{8, 2}, {7, 3}} {
		if err := m.deliverLocalReceive(tc.owner, 1, tc.sender, reply); err == nil || c.Ready() {
			t.Fatal("foreign reply admitted", tc, err)
		}
	}
	peer.retired = true
	if err := m.deliverLocalReceive(7, 1, 2, reply); err == nil {
		t.Fatal("retired peer admitted")
	}
	peer.retired = false
	if err := m.deliverLocalReceive(7, 1, 2, reply); err != nil || !c.Ready() {
		t.Fatal(err)
	}
	if err := m.deliverLocalReceive(7, 1, 2, reply); err == nil {
		t.Fatal("duplicate reply admitted")
	}
}
