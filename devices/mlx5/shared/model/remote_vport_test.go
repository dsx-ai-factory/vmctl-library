// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/functioncontrol"
	"testing"
)

func TestRemoteVportReadOnlyRoleAndPresence(t *testing.T) {
	m, _ := newTestModel(t)
	m.ConfigureFunction(true, true, 9, func(bool) {})
	m.initialized = true
	m.setHostGate(true)
	m.userContexts[2] = true
	in := make([]byte, 16)
	in[8] = 0x80
	binary.BigEndian.PutUint16(in[2:], 2)
	if out := firmware(t, m, 0x754, in, 272); out[0] != 5 {
		t.Fatal("phantom remote vport")
	}
	v := functioncontrol.VportSnapshot{Admin: 2, Up: true}
	set(v.Context[:], "nic_vport_context", "mtu", 4096)
	copy(v.Context[246:], []byte{2, 1, 2, 3, 4, 5})
	m.SetRemoteVport(v, true)
	out := firmware(t, m, 0x754, in, 272)
	if out[0] != 0 || get(out[16:], "nic_vport_context", "mtu") != 4096 || out[267] != 5 {
		t.Fatal("wrong remote context")
	}
	if out := firmware(t, m, 0x750, in, 16); out[0] != 0 || out[15] != 0x21 {
		t.Fatal("wrong remote state")
	}
	m.setHostGate(false)
	if out := firmware(t, m, 0x750, in, 16); out[15] != 0x20 {
		t.Fatal("revoked grant reported operational")
	}
	bad := append([]byte(nil), in...)
	bad[11] = 1
	if out := firmware(t, m, 0x754, bad, 272); out[0] != 3 {
		t.Fatal("phantom VF")
	}
	if out := firmware(t, m, 0x754, in, 280); out[0] != 0 || get(out[16:], "nic_vport_context", "allowed_list_size") != 0 {
		t.Fatal("empty observed address list failed")
	}
	if out := firmware(t, m, 0x751, in, 16); out[0] == 0 {
		t.Fatal("management write accepted")
	}
	m.SetRemoteVport(v, false)
	if out := firmware(t, m, 0x754, in, 272); out[0] != 5 {
		t.Fatal("disconnected host queried")
	}
	host, _ := newTestModel(t)
	host.initialized = true
	host.userContexts[2] = true
	if out := firmware(t, host, 0x754, in, 272); out[0] != 3 {
		t.Fatal("host gained remote access")
	}
	in[8] = 0
	if out := firmware(t, host, 0x754, in, 272); out[0] != 0 {
		t.Fatal("host cannot read own context")
	}
	delete(m.userContexts, 2)
	in[8] = 0x80
	if out := firmware(t, m, 0x754, in, 272); out[0] != 3 {
		t.Fatal("destroyed DEVX context accepted")
	}
}
