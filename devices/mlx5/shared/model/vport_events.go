// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/functioncontrol"
)

var vportEventFields = []string{"arm_change_event", "event_on_mtu", "event_on_promisc_change", "event_on_vlan_change", "event_on_mc_address_change", "event_on_uc_address_change"}

// The subscription belongs to the manager, not the observed host context.
// Arming never modifies host memory or changes the host's own subscription.
func (m *Model) armRemoteVport(in, out []byte) error {
	if len(in) != 512 || binary.BigEndian.Uint16(in[2:4]) != 0 || !allZero(in[4:8]) || binary.BigEndian.Uint32(in[12:16]) != 0x20 || !allZero(in[16:256]) {
		out[0] = 3
		return nil
	}
	var subscription [256]byte
	for _, name := range vportEventFields {
		set(subscription[:], "nic_vport_context", name, get(in[256:], "nic_vport_context", name))
	}
	if string(subscription[:]) != string(in[256:]) {
		out[0] = 3
		return nil
	}
	m.remoteVportEvents = subscription
	return nil
}
func (m *Model) observeRemoteVport(v functioncontrol.VportSnapshot, present bool) {
	if !present || !m.remoteVportPresent || get(m.remoteVportEvents[:], "nic_vport_context", "arm_change_event") == 0 {
		return
	}
	old := m.remoteVport
	changed := func(event string, change bool) bool {
		return change && get(m.remoteVportEvents[:], "nic_vport_context", event) != 0
	}
	fire := changed("event_on_mtu", get(v.Context[:], "nic_vport_context", "mtu") != get(old.Context[:], "nic_vport_context", "mtu"))
	for k, event := range []string{"event_on_uc_address_change", "event_on_mc_address_change", "event_on_vlan_change"} {
		fire = fire || changed(event, v.Counts[k] != old.Counts[k] || v.Lists[k] != old.Lists[k])
	}
	for _, field := range []string{"promisc_uc", "promisc_mc", "promisc_all"} {
		fire = fire || changed("event_on_promisc_change", get(v.Context[:], "nic_vport_context", field) != get(old.Context[:], "nic_vport_context", field))
	}
	if !fire {
		return
	}
	set(m.remoteVportEvents[:], "nic_vport_context", "arm_change_event", 0)
	m.queueManagementEvent(&m.remoteVportPending, 0x0d)
}
