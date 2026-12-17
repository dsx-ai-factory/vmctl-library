// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/functioncontrol"
)

func (m *Model) LocalVport() functioncontrol.VportSnapshot {
	v := functioncontrol.VportSnapshot{Admin: m.port.vportAdmin, Up: m.enabled && m.initialized && m.linkUp(), Context: m.port.context}
	v.CapsValid = m.enabled
	v.CurrentCaps = m.caps
	v.MaximumCaps = m.maximumCaps()
	v.CurrentCaps2 = m.general2Caps()
	v.MaximumCaps2 = m.general2Caps()
	v.Counters = m.vportCounters()
	for k, list := range m.port.lists {
		size := 8
		if k == 2 {
			size = 4
		}
		v.Counts[k] = byte(len(list) / size)
		copy(v.Lists[k][:], list)
	}
	return v
}
func (m *Model) SetRemoteVport(v functioncontrol.VportSnapshot, present bool) {
	if m.embedded {
		m.observeRemoteVport(v, present)
		m.remoteVport, m.remoteVportPresent = v, present
	}
}

// remoteVportCommand addresses the authenticated host PF only. Queries use
// observations; kernel event/policy writes affect manager-owned state, never DMA.
func (m *Model) remoteVportCommand(op uint16, in, out []byte) error {
	if op == 0x770 {
		return m.queryRemoteVportCounters(in, out)
	}
	if m.embedded && in[8] == 0x80 && binary.BigEndian.Uint16(in[10:12]) == uplinkVport {
		return m.uplinkNICQuery(op, in, out)
	}
	if m.embedded && in[8] == 0x80 && binary.BigEndian.Uint16(in[10:12]) == managerVport {
		return m.managerNICQuery(op, in, out)
	}
	if !m.embedded || in[8] != 0x80 || in[9] != 0 || binary.BigEndian.Uint16(in[10:12]) != 0 {
		out[0] = 3
		return nil
	}
	if (op == 0x750 || op == 0x751) && binary.BigEndian.Uint16(in[6:8]) == 1 {
		return m.remoteAdminCommand(op, in, out)
	}
	if op == 0x755 {
		return m.armRemoteVport(in, out)
	}
	if op != 0x750 && op != 0x754 {
		out[0] = 2
		return nil
	}
	if len(in) != 16 || !allZero(in[4:6]) || in[12]&0xf8 != 0 || !allZero(in[13:]) || op == 0x750 && in[12] != 0 {
		out[0] = 3
		return nil
	}
	if !m.remoteVportPresent && m.hostFactoryMAC == [6]byte{} {
		out[0] = 5
		return nil
	}
	v := m.remoteVport
	if !m.remoteVportPresent {
		// Physical slot identity exists independently of its guest driver.
		v = functioncontrol.VportSnapshot{Admin: 2}
		copy(v.Context[246:252], m.hostFactoryMAC[:])
		set(v.Context[:], "nic_vport_context", "mtu", 1522)
		for _, name := range []string{"system_image_guid", "node_guid", "port_guid"} {
			set(v.Context[:], "nic_vport_context", name, m.deviceGUID)
		}
		set(v.Context[:], "nic_vport_context", "system_image_guid", get(m.port.context[:], "nic_vport_context", "system_image_guid"))
	}
	if op == 0x750 {
		out[15] = v.Admin << 4
		if v.Up && m.hostEnabled && m.remoteAdmin != 0 {
			out[15] |= 1
		}
	} else {
		kind := int(in[12] & 7)
		if kind > 2 {
			out[0] = 3
			return nil
		}
		size := 8
		if kind == 2 {
			size = 4
		}
		if (len(out)-272)%size != 0 {
			out[0] = 3
			return nil
		}
		count := min(int(v.Counts[kind]), (len(out)-272)/size)
		copy(out[16:272], v.Context[:])
		if m.remoteVFNumber != 0 && m.vfVports[m.remoteVFNumber].mac != [6]byte{} {
			copy(out[262:268], m.hostFactoryMAC[:])
		}
		if m.remoteVFNumber != 0 {
			applyVFGUID(out[16:], m.vfVports[m.remoteVFNumber].guid)
		}
		set(out[16:], "nic_vport_context", "allowed_list_type", uint64(kind))
		set(out[16:], "nic_vport_context", "allowed_list_size", uint64(count))
		for _, name := range vportEventFields {
			set(out[16:], "nic_vport_context", name, get(m.remoteVportEvents[:], "nic_vport_context", name))
		}
		copy(out[272:], v.Lists[kind][:count*size])
	}
	return nil
}

// Explicit manager NIC reads are aliases of this frontend's own NIC context.
// They do not expose the host observation or extend remote write authority.
func (m *Model) managerNICQuery(op uint16, in, out []byte) error {
	if op != 0x750 && op != 0x754 {
		out[0] = 2
		return nil
	}
	if len(in) != 16 || !allZero(in[4:8]) || in[9] != 0 || in[12] > 2 || !allZero(in[13:]) || op == 0x750 && in[12] != 0 {
		out[0] = 3
		return nil
	}
	if op == 0x754 {
		stride := 8
		if in[12] == 2 {
			stride = 4
		}
		if (len(out)-272)%stride != 0 {
			out[0] = 3
			return nil
		}
	}
	local := bytes.Clone(in)
	clear(local[8:12])
	return m.portCommand(op, local, out)
}
