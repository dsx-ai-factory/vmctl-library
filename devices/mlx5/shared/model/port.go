// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package model

import (
	"bytes"
	"encoding/binary"

	"github.com/NVIDIA/vmctl/devices/mlx5/shared/limits"
)

type portState struct {
	context     [256]byte
	lists       [3][]byte
	admin       byte
	vportAdmin  byte
	eswAdmin    byte
	uplinkAdmin byte
	mtu         uint16
	mac         [6]byte
}

func (m *Model) SetMAC(mac [6]byte) {
	m.port.mac = mac
	copy(m.port.context[246:252], mac[:])
}

func (m *Model) initPort() {
	mac := m.port.mac
	previousNode := get(m.port.context[:], "nic_vport_context", "node_guid")
	previousPort := get(m.port.context[:], "nic_vport_context", "port_guid")
	nodeGUID := uint64(0x0200000000000001)
	if m.deviceGUID != 0 {
		nodeGUID = m.deviceGUID
	}

	if mac == [6]byte{} {
		mac = [6]byte{2, 0, 0, 0, 0, 1}
	}
	m.port = portState{admin: 1, vportAdmin: 2, eswAdmin: 2, uplinkAdmin: 2, mtu: 1522}
	m.SetMAC(mac)
	set(m.port.context[:], "nic_vport_context", "mtu", 1522)
	// A common switch ID lets userspace resolve destinations through one
	// proxy context. Independent planes reuse context-local port indices, so
	// they must have distinct IDs until complete shared-FDB support is wired.
	switchGUID := nodeGUID
	if m.multiportFDB == nil && !m.multiportDriver {
		switchGUID ^= uint64(m.plane) << 56
	}
	if m.parent != nil {
		// Child functions belong to their parent's configured forwarding domain.
		switchGUID = get(m.parent.port.context[:], "nic_vport_context", "system_image_guid")
	}
	m.setSwitchGUID(switchGUID)

	set(m.port.context[:], "nic_vport_context", "node_guid", nodeGUID)
	set(m.port.context[:], "nic_vport_context", "port_guid", nodeGUID)
	if m.parent != nil && m.sf == nil {
		applyVFGUID(m.port.context[:], m.parent.vfDefaultGUID[m.function-1])
	}
	if m.sf != nil {
		set(m.port.context[:], "nic_vport_context", "node_guid", previousNode)
		set(m.port.context[:], "nic_vport_context", "port_guid", previousPort)
	}
}

// Keep existing children in their parent's forwarding domain without resetting
// their resources or their separately configured node and port GUIDs.
func (m *Model) setSwitchGUID(guid uint64) {
	set(m.port.context[:], "nic_vport_context", "system_image_guid", guid)
	for _, sf := range m.sfs {
		if sf.model != nil {
			sf.model.setSwitchGUID(guid)
		}
	}
	for _, vf := range m.vfs {
		if vf != nil {
			vf.setSwitchGUID(guid)
		}
	}
}

func (m *Model) portCommand(op uint16, in, out []byte) error {
	minIn, minOut := 16, 16
	if op == 0x770 {
		minIn, minOut = 32, 528
	}
	if op == 0x754 {
		minOut = 272
	}
	if op == 0x755 {
		minIn = 512
	}
	if len(in) < minIn {
		out[0] = 0x50
		return nil
	}
	if len(out) < minOut {
		out[0] = 0x51
		return nil
	}
	if op == 0x770 && (!allZero(in[2:6]) || in[9] > 1 || !allZero(in[12:24]) || in[24]&0x7f != 0 || !allZero(in[25:32])) {
		out[0] = 3
		return nil
	}
	if !m.initialized && m.sf == nil {
		out[0] = 4
		return nil
	}
	modifier := binary.BigEndian.Uint16(in[6:8])
	if m.embedded && (op == 0x750 || op == 0x751) && (modifier == 2 || modifier == 1 && (in[8] == 0 || binary.BigEndian.Uint16(in[10:12]) == managerVport)) {
		return m.localESWState(op, in, out)
	}
	if modifier != 0 && !(modifier == 1 && m.embedded && in[8] == 0x80 && (op == 0x750 || op == 0x751)) {
		out[0] = 3
		return nil
	}

	if in[8]&0x80 != 0 {
		if handled, err := m.remoteVFCommand(op, in, out); handled {
			return err
		}
		if handled, err := m.remoteSFVport(op, in, out); handled {
			return err
		}
		return m.remoteVportCommand(op, in, out)
	}
	if in[8] != 0 || binary.BigEndian.Uint16(in[10:12]) != 0 {
		out[0] = 3
		return nil
	}
	switch op {
	case 0x770:
		m.queryVportCounters(in, out)
	case 0x750:
		out[15] = m.port.vportAdmin << 4
		if m.linkUp() {
			out[15] |= 1
		}
	case 0x751:
		state := in[15] >> 4
		if state > 2 {
			out[0] = 3
			return nil
		}
		wasUp := m.linkUp()
		m.port.vportAdmin = state
		return m.notifyPortChange(wasUp)
	case 0x754:
		copy(out[16:272], m.port.context[:])
		kind := get(in, "query_nic_vport_context_in", "allowed_list_type")
		if kind > 2 {
			out[0] = 3
			return nil
		}
		list := m.port.lists[kind]
		size := 8
		if kind == 2 {
			size = 4
		}
		count := min(len(list)/size, (len(out)-272)/size)
		set(out[16:272], "nic_vport_context", "allowed_list_type", kind)
		set(out[16:272], "nic_vport_context", "allowed_list_size", uint64(count&0xffff))
		copy(out[272:], list[:count*size])
	case 0x755:
		selector := in[12:16]
		ctx := in[256:]
		mask := binary.BigEndian.Uint32(selector)
		allowed := uint32(0x7e) // Ethernet context and change events.
		if m.parent != nil && m.sf == nil {
			applyVFGUID(m.port.context[:], m.parent.vfDefaultGUID[m.function-1])
		}
		if m.sf != nil {
			allowed |= 0x300
		}

		// Function GUIDs assigned by the manager.

		if mask&^allowed != 0 {
			out[0] = 3
			return nil
		}
		next := m.port
		if mask&2 != 0 {
			set(next.context[:], "nic_vport_context", "roce_en", get(ctx, "nic_vport_context", "roce_en"))
		}
		if get(selector, "modify_nic_vport_field_select", "change_event") != 0 {
			for _, name := range []string{"arm_change_event", "event_on_mtu", "event_on_promisc_change", "event_on_vlan_change", "event_on_mc_address_change", "event_on_uc_address_change"} {
				set(next.context[:], "nic_vport_context", name, get(ctx, "nic_vport_context", name))
			}
		}
		if get(selector, "modify_nic_vport_field_select", "port_guid") != 0 {
			set(next.context[:], "nic_vport_context", "port_guid", get(ctx, "nic_vport_context", "port_guid"))
		}
		if get(selector, "modify_nic_vport_field_select", "node_guid") != 0 {
			set(next.context[:], "nic_vport_context", "node_guid", get(ctx, "nic_vport_context", "node_guid"))
		}
		if get(selector, "modify_nic_vport_field_select", "mtu") != 0 {
			mtu := get(ctx, "nic_vport_context", "mtu")
			if mtu < 64 || mtu > limits.MaxFrame {
				out[0] = 3
				return nil
			}
			set(next.context[:], "nic_vport_context", "mtu", mtu)
		}
		if get(selector, "modify_nic_vport_field_select", "promisc") != 0 {
			for _, name := range []string{"promisc_uc", "promisc_mc", "promisc_all"} {
				set(next.context[:], "nic_vport_context", name, get(ctx, "nic_vport_context", name))
			}
		}
		if get(selector, "modify_nic_vport_field_select", "permanent_address") != 0 {
			mac := ctx[246:252]
			if mac[0]&1 != 0 || allZero(mac) {
				out[0] = 3
				return nil
			}
			copy(next.mac[:], mac)
			copy(next.context[246:252], mac)
		}
		if get(selector, "modify_nic_vport_field_select", "addresses_list") != 0 {
			kind := get(ctx, "nic_vport_context", "allowed_list_type")
			count := get(ctx, "nic_vport_context", "allowed_list_size")
			size := uint64(8)
			if kind == 2 {
				size = 4
			}
			if kind > 2 || count > 64 || uint64(len(ctx)) != 256+count*size {
				out[0] = 3
				return nil
			}
			next.lists[kind] = bytes.Clone(ctx[256:])
		}
		m.port = next
	}
	return nil
}

func (m *Model) portRegister(id uint16, write bool, in, out []byte) {
	layout := ""
	switch id {
	case 0x5002:
		layout = "pmlp_reg"
	case 0x5003:
		layout = "pmtu_reg"
	case 0x5004:
		layout = "ptys_reg"
	case 0x5006:
		layout = "paos_reg"
	case 0x5008:
		layout = "ppcnt_reg"
	default:
		out[0] = 2
		return
	}
	size := layoutSize(layout)
	if len(in) < 16+size {
		out[0] = 0x50
		return
	}
	if len(out) < 16+size {
		out[0] = 0x51
		return
	}
	payload := in[16:]
	reply := out[16:]
	if get(payload, layout, "local_port") != 1 {
		out[0] = 3
		return
	}
	set(reply, layout, "local_port", 1)
	switch id {
	case 0x5002:
		if write {
			out[0] = 3
			return
		}
		set(reply, layout, "width", 1)
	case 0x5003:
		if write {
			mtu := get(payload, layout, "admin_mtu")
			if mtu < 64 || mtu > limits.MaxFrame {
				out[0] = 3
				return
			}
			m.port.mtu = uint16(mtu)
		}
		set(reply, layout, "max_mtu", limits.MaxFrame)
		set(reply, layout, "admin_mtu", uint64(m.port.mtu))
		set(reply, layout, "oper_mtu", uint64(m.port.mtu))
	case 0x5004:
		// A nonstandard modeled speed uses PTYS's explicit data-rate fallback,
		// rather than advertising the legacy 1-Gb/s protocol at another rate.
		legacy := uint64(0)
		if m.portLineRateBPS() == 1000000000 {
			legacy = 1
		}
		if write && (get(payload, layout, "eth_proto_admin") != legacy || get(payload, layout, "ext_eth_proto_admin") != 0) {
			out[0] = 3
			return
		}
		set(reply, layout, "proto_mask", 4)
		for _, name := range []string{"eth_proto_capability", "eth_proto_admin", "eth_proto_oper"} {
			set(reply, layout, name, legacy)
		}
		set(reply, layout, "data_rate_oper", m.portLineRateBPS()/100000000)
	case 0x5006:
		if write && get(payload, layout, "ase") != 0 {
			status := get(payload, layout, "admin_status")
			if status != 1 && status != 2 {
				out[0] = 3
				return
			}
			m.port.admin = byte(status)
		}
		set(reply, layout, "admin_status", uint64(m.port.admin))
		status := uint64(2)
		if m.port.admin == 1 && m.link != nil {
			status = 1
		}
		set(reply, layout, "oper_status", status)
	case 0x5008:
		if write {
			out[0] = 3
			return
		}
		// Every ConnectX ASIC always carries IEEE 802.3 (0), RFC 2863 (1), and
		// RFC 2819 (2) counters; the stock driver queries these three
		// unconditionally at netdev bring-up, independent of PCAM/MCAM
		// capability discovery, which this model does not advertise. Richer
		// groups (per-priority, physical layer, ...) stay behind those
		// unadvertised capability bits, so the driver never requests them.
		switch get(payload, layout, "grp") {
		case 0, 1, 2:
			// This model does not track per-packet traffic statistics, so
			// every counter reads zero; only the register transaction itself
			// is modeled.
		default:
			out[0] = 3
			return
		}
	}
}

func (m *Model) linkUp() bool {
	return m.transportAvailable() && m.port.admin == 1 && m.port.vportAdmin != 0 && m.port.eswAdmin != 0 && m.link != nil
}

func (m *Model) notifyPortChange(wasUp bool) error {
	m.syncPhysicalPort()
	if wasUp == m.linkUp() {
		return nil
	}
	if m.linkUp() {
		owner := m.dispatchOwner()
		if owner.notifier != nil {
			owner.notifier.Notify()
		}
		m.schedule(packetWork{model: m, kind: workReceive})
	} else {
		m.discardLinkPackets()
	}
	m.queuePortChange(m.linkUp())
	return m.flushPortChanges()
}

func (m *Model) notifyVportObservation() {
	if m.managedHost && m.notifier != nil {
		m.notifier.Notify()
	}
}
