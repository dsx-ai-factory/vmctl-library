// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/functioncontrol"
	"testing"
)

func armVportRequest(events ...string) []byte {
	in := make([]byte, 512)
	in[8] = 0x80
	in[15] = 0x20
	set(in[256:], "nic_vport_context", "arm_change_event", 1)
	for _, event := range events {
		set(in[256:], "nic_vport_context", event, 1)
	}
	return in
}
func TestRemoteVportListsAndBounds(t *testing.T) {
	m, _ := newTestModel(t)
	m.embedded = true
	m.initialized = true
	v := functioncontrol.VportSnapshot{Admin: 2}
	for k := range v.Lists {
		size := 8
		if k == 2 {
			size = 4
		}
		v.Counts[k] = 64
		for i := 0; i < 64*size; i++ {
			v.Lists[k][i] = byte(i + 1)
		}
	}
	m.SetRemoteVport(v, true)
	for k := 0; k < 3; k++ {
		size := 8
		if k == 2 {
			size = 4
		}
		in := make([]byte, 16)
		in[8] = 0x80
		in[12] = byte(k)
		for _, count := range []int{0, 1, 64, 65} {
			out := firmware(t, m, 0x754, in, 272+count*size)
			want := min(count, 64)
			if out[0] != 0 || get(out[16:], "nic_vport_context", "allowed_list_size") != uint64(want) || !bytes.Equal(out[272:272+want*size], v.Lists[k][:want*size]) {
				t.Fatal("list query", k, count)
			}
		}
	}
	in := make([]byte, 16)
	in[8] = 0x80
	in[12] = 3
	if firmware(t, m, 0x754, in, 280)[0] != 3 {
		t.Fatal("unknown list")
	}
	in[12] = 0
	if firmware(t, m, 0x754, in, 273)[0] != 3 {
		t.Fatal("partial entry")
	}
	m.SetRemoteVport(v, false)
	if firmware(t, m, 0x754, in, 280)[0] != 5 {
		t.Fatal("stale list after disconnect")
	}
}
func TestRemoteVportEventSelectionOneShotAndFullEQ(t *testing.T) {
	m, mem := newTestModel(t)
	id := createTestEQ(t, m)
	m.embedded = true
	eq := m.eqs[id]
	eq.mask[0] = 1 << 13
	eq.armed = true
	v := functioncontrol.VportSnapshot{}
	m.SetRemoteVport(v, true)
	mustCommand(t, m, 0x755, armVportRequest("event_on_mc_address_change"))
	v.Counts[0] = 1
	v.Lists[0][7] = 9
	m.SetRemoteVport(v, true)
	if len(m.remoteVportPending) != 0 {
		t.Fatal("unselected change fired")
	}
	second := *eq
	second.Pages = []uint64{0x21000}
	m.eqs[2] = &second
	eq.producer = 4
	v.Counts[1] = 1
	v.Lists[1][7] = 8
	m.SetRemoteVport(v, true)
	if get(m.remoteVportEvents[:], "nic_vport_context", "arm_change_event") != 0 {
		t.Fatal("not one shot")
	}
	if err := m.HandleEvents(); err != nil {
		t.Fatal(err)
	}
	if len(m.remoteVportPending) != 1 || eq.producer != 4 || second.producer != 1 {
		t.Fatal("full EQ lost event")
	}
	eq.consumer = 4
	if err := m.HandleEvents(); err != nil {
		t.Fatal(err)
	}
	if eq.producer != 5 || second.producer != 1 || len(m.remoteVportPending) != 0 || mem.data[0x20001] != 0xd || mem.data[0x20022] != 0 || mem.data[0x20023] != 0 {
		t.Fatal("EQ event payload or publication")
	}
	v.Lists[1][7] = 7
	m.SetRemoteVport(v, true)
	if err := m.HandleEvents(); err != nil {
		t.Fatal(err)
	}
	if eq.producer != 5 {
		t.Fatal("unarmed event")
	}
	mustCommand(t, m, 0x755, armVportRequest("event_on_mtu"))
	set(v.Context[:], "nic_vport_context", "mtu", 2048)
	m.SetRemoteVport(v, true)
	if err := m.HandleEvents(); err != nil {
		t.Fatal(err)
	}
	if eq.producer != 6 {
		t.Fatal("rearm failed")
	}
	m.Reset()
	if len(m.remoteVportPending) != 0 || m.remoteVportEvents != [256]byte{} {
		t.Fatal("reset retained subscription")
	}
}
func TestRemoteVportArmingRejectsPolicyAndForeignUID(t *testing.T) {
	m, _ := newTestModel(t)
	m.embedded = true
	m.initialized = true
	m.userContexts[3] = true
	in := armVportRequest("event_on_mtu")
	in[3] = 3
	if firmware(t, m, 0x755, in, 16)[0] == 0 {
		t.Fatal("userspace armed manager subscription")
	}
	in[3] = 0
	set(in[256:], "nic_vport_context", "promisc_all", 1)
	if firmware(t, m, 0x755, in, 16)[0] != 3 {
		t.Fatal("remote policy silently accepted")
	}
	in = armVportRequest("event_on_mtu")
	m.embedded = false
	if firmware(t, m, 0x755, in, 16)[0] != 3 {
		t.Fatal("host armed remote subscription")
	}
}

func TestRemoteVportEveryEventSelector(t *testing.T) {
	for _, event := range vportEventFields[1:] {
		t.Run(event, func(t *testing.T) {
			m, _ := newTestModel(t)
			id := createTestEQ(t, m)
			m.embedded = true
			m.eqs[id].mask[0] = 1 << 13
			v := functioncontrol.VportSnapshot{}
			set(v.Context[:], "nic_vport_context", "arm_change_event", 1)
			m.SetRemoteVport(v, true)
			mustCommand(t, m, 0x755, armVportRequest(event))
			switch event {
			case "event_on_mtu":
				set(v.Context[:], "nic_vport_context", "mtu", 4096)
			case "event_on_promisc_change":
				set(v.Context[:], "nic_vport_context", "promisc_all", 1)
			default:
				k := 0
				if event == "event_on_mc_address_change" {
					k = 1
				}
				if event == "event_on_vlan_change" {
					k = 2
				}
				v.Counts[k] = 1
				v.Lists[k][3] = 1
			}
			m.SetRemoteVport(v, true)
			if err := m.HandleEvents(); err != nil {
				t.Fatal(err)
			}
			if m.eqs[id].producer != 1 {
				t.Fatal("selected change missed")
			}
			if get(m.remoteVport.Context[:], "nic_vport_context", "arm_change_event") != 1 {
				t.Fatal("manager disarmed host subscription")
			}
		})
	}
}
