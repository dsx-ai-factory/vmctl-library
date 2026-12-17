// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/functioncontrol"
	"github.com/NVIDIA/vmctl/internal/diagnostic"
)

// VF observations and policies belong to the ECPF. No view contains host DMA.
type vfVport struct {
	snapshot     functioncontrol.VportSnapshot
	present      bool
	admin        byte
	mac          [6]byte
	guid         functioncontrol.VFGUIDPolicy
	subscription [256]byte
	pending      map[byte]*eventQueue
	link         PacketLink
}

func (m *Model) ConfigureVFCapacity(count uint16) error {
	if m.connectX9 || count > MaxVFs || m.parent != nil || m.enabled {
		return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "BF4 VF capacity must be configured before initialization, at most 63"}
	}
	m.hostVFMax = count
	return nil
}
func (m *Model) SetVFLimit(count uint16) error {
	if m.connectX9 || m.enabled || count > m.vfCount {
		return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "BF4 VF limit requires a declared inactive PF"}
	}
	m.vfLimit = count
	return nil
}
func (m *Model) SetVFAdminPublisher(publish func(uint16, byte)) { m.vfAdminPublisher = publish }
func (m *Model) SetRemoteVFInventory(total, count uint16) error {
	if m.connectX9 || !m.embedded || total != m.hostVFMax || count > total {
		return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "BF4 remote VF inventory does not match its configured host capacity"}
	}
	if m.remoteVFCount != count {
		m.remoteVFCount = count
		m.queueManagementEvent(&m.functionChangePending, 0x0e)
	}
	return nil
}
func (m *Model) SetRemoteVF(number uint16, v functioncontrol.VportSnapshot, present bool, link PacketLink) error {
	if m.connectX9 || !m.embedded || number == 0 || number > m.hostVFMax {
		return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "invalid BF4 remote VF number"}
	}
	if m.vfVports[number] == nil {
		m.vfVports[number] = &vfVport{admin: 2}
	}
	view := m.vfVports[number]
	view.link = link
	if !present {
		view.admin = 2
		view.subscription = [256]byte{}
		view.pending = nil
	}
	// Existing vport event validation and coalescing operate in this manager's
	// serialized callback, with the per-function view restored before returning.
	return m.withVFView(number, func() error {
		m.observeRemoteVport(v, present)
		m.remoteVport, m.remoteVportPresent = v, present
		return nil
	})
}
func VFAddress(base [6]byte, plane uint8, number uint16) [6]byte {
	base[4] ^= 0x80
	base[5] = byte(number) | (plane << 6)
	return base
}
func (m *Model) withVFView(number uint16, run func() error) error {
	view := m.vfVports[number]
	old := vfVport{snapshot: m.remoteVport, present: m.remoteVportPresent, admin: m.remoteAdmin, subscription: m.remoteVportEvents, pending: m.remoteVportPending}
	oldMAC, oldPublisher, oldNumber := m.hostFactoryMAC, m.hostAdminPublisher, m.remoteVFNumber
	m.remoteVport, m.remoteVportPresent, m.remoteAdmin = view.snapshot, view.present, view.admin
	m.remoteVportEvents, m.remoteVportPending = view.subscription, view.pending
	m.hostFactoryMAC = VFAddress(oldMAC, m.plane, number)
	if view.mac != [6]byte{} {
		m.hostFactoryMAC = view.mac
	}
	m.remoteVFNumber = number
	m.hostAdminPublisher = func(admin byte) {
		if m.vfAdminPublisher != nil {
			m.vfAdminPublisher(number, admin)
		}
	}
	defer func() {
		view.snapshot, view.present, view.admin = m.remoteVport, m.remoteVportPresent, m.remoteAdmin
		view.subscription, view.pending = m.remoteVportEvents, m.remoteVportPending
		m.remoteVport, m.remoteVportPresent, m.remoteAdmin = old.snapshot, old.present, old.admin
		m.remoteVportEvents, m.remoteVportPending = old.subscription, old.pending
		m.hostFactoryMAC, m.hostAdminPublisher, m.remoteVFNumber = oldMAC, oldPublisher, oldNumber
	}()
	return run()
}
func (m *Model) remoteVFCommand(op uint16, in, out []byte) (bool, error) {
	number := binary.BigEndian.Uint16(in[10:12])
	if m.connectX9 || !m.embedded || in[8] != 0x80 || number == 0 || number > m.hostVFMax {
		return false, nil
	}
	if m.vfVports[number] == nil {
		m.vfVports[number] = &vfVport{admin: 2}
	}
	if op == 0x755 && len(in) == 512 && binary.BigEndian.Uint32(in[12:16]) & ^uint32(0x300) == 0 && binary.BigEndian.Uint32(in[12:16]) != 0 {
		return true, m.modifyVFDefaultGUID(number, in, out)
	}
	if op == 0x755 && len(in) == 512 && binary.BigEndian.Uint32(in[12:16]) == 8 {
		return true, m.modifyVFDefaultMAC(number, in, out)
	}
	local := bytes.Clone(in)
	clear(local[10:12])
	return true, m.withVFView(number, func() error {
		if op == 0x100 {
			return m.remoteCapabilities(local, out)
		}
		return m.remoteVportCommand(op, local, out)
	})
}
func (m *Model) flushVFVportEvents() error {
	for number, view := range m.vfVports {
		if view == nil || len(view.pending) == 0 {
			continue
		}
		if err := m.withVFView(uint16(number), func() error { return m.flushManagementEvent(m.remoteVportPending, 0x0d) }); err != nil {
			return err
		}
	}
	return nil
}

func (m *Model) SetVFMACPublisher(publish func(uint16, [6]byte) error) { m.vfMACPublisher = publish }
func (m *Model) modifyVFDefaultMAC(number uint16, in, out []byte) error {
	var mac [6]byte
	copy(mac[:], in[502:508])
	if binary.BigEndian.Uint16(in[2:4]) != 0 || !allZero(in[4:8]) || in[9] != 0 || !allZero(in[16:502]) || !allZero(in[508:]) || !functioncontrol.ValidVFMAC(mac) {
		m.resourceFailure(out, 3)
		return nil
	}
	if m.vfMACPublisher != nil {
		if err := m.vfMACPublisher(number, mac); err != nil {
			return err
		}
	}
	m.vfVports[number].mac = mac
	return nil
}

// SetVFDefaultMAC caches authenticated slot defaults on the PF. Existing VFs
// latch a new default on their next HCA enable, matching host driver reload.
func (m *Model) SetVFDefaultMAC(number uint16, mac [6]byte) error {
	if m.embedded || m.parent != nil || number == 0 || number > m.vfLimit || mac != [6]byte{} && !functioncontrol.ValidVFMAC(mac) {
		return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "invalid BF4 host VF MAC policy"}
	}
	m.vfDefaultMAC[number-1] = mac
	return nil
}

func (m *Model) SetVFGUIDPublisher(publish func(uint16, functioncontrol.VFGUIDPolicy) error) {
	m.vfGUIDPublisher = publish
}
func (m *Model) modifyVFDefaultGUID(number uint16, in, out []byte) error {
	local := bytes.Clone(in)
	clear(local[12:16])
	fields := binary.BigEndian.Uint32(in[12:16])
	p := m.vfVports[number].guid
	for _, f := range []struct {
		name string
		mask uint32
		flag byte
	}{{"node_guid", 0x200, 1}, {"port_guid", 0x100, 2}} {
		if fields&f.mask != 0 {
			value := get(in[256:], "nic_vport_context", f.name)
			set(local[256:], "nic_vport_context", f.name, 0)
			p.Fields |= f.flag
			if f.flag == 1 {
				p.Node = value
			} else {
				p.Port = value
			}
		}
	}
	if binary.BigEndian.Uint16(in[2:4]) != 0 || !allZero(in[4:8]) || in[9] != 0 || !allZero(local[12:]) {
		m.resourceFailure(out, 3)
		return nil
	}
	if m.vfGUIDPublisher != nil {
		if err := m.vfGUIDPublisher(number, p); err != nil {
			return err
		}
	}
	m.vfVports[number].guid = p
	return nil
}
func (m *Model) SetVFDefaultGUID(number uint16, p functioncontrol.VFGUIDPolicy) error {
	if m.embedded || m.parent != nil || number == 0 || number > m.vfLimit || p.Fields != 0 && !p.Valid() {
		return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "invalid BF4 VF GUID policy"}
	}
	m.vfDefaultGUID[number-1] = p
	return nil
}
func applyVFGUID(context []byte, p functioncontrol.VFGUIDPolicy) {
	if p.Fields&1 != 0 {
		set(context, "nic_vport_context", "node_guid", p.Node)
	}
	if p.Fields&2 != 0 {
		set(context, "nic_vport_context", "port_guid", p.Port)
	}
}
