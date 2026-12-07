// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package model

import (
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/hws"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/steering"
)

// metadataSet represents bounded SET/COPY operations on supported C registers. These actions
// operate on packet metadata, never on guest Ethernet bytes.
const modifyHeaderLimit = 128 // One context per host/SF/uplink, plus replacement headroom.

type metadataSet struct {
	mask, value        uint32
	dst, src           int
	srcShift, dstShift uint32
	copy               bool
	toRegisterB        bool
	fromRegisterA      bool
	fromHashResult     bool
}

type modifyHeader struct {
	owner   uint16
	kind    byte
	actions []metadataSet
}

func (a metadataSet) apply(match *[512]byte) {
	steering.MetadataAction{Mask: a.mask, Value: a.value, Destination: a.dst, Source: a.src, SourceShift: a.srcShift, DestinationShift: a.dstShift, Copy: a.copy}.Apply(match)
}

// Owned NIC_RX/FDB and kernel-only ingress ACL contexts share register edits.
// Other fields/actions remain unsupported.
func (m *Model) modifyHeaderCommand(op uint16, in, out []byte) error {
	if len(in) < 16 {
		m.resourceFailure(out, 0x50)
		return nil
	}
	if len(out) < 16 {
		m.resourceFailure(out, 0x51)
		return nil
	}
	if !m.initialized {
		m.resourceFailure(out, 4)
		return nil
	}
	uid, owned := m.steeringOwner(in)
	if !owned || !allZero(in[4:8]) {
		m.resourceFailure(out, 3)
		return nil
	}
	if op == 0x941 {
		if len(in) != 16 || !allZero(in[12:]) {
			m.resourceFailure(out, 3)
			return nil
		}
		id := binary.BigEndian.Uint32(in[8:12])
		if m.modifyHeaders[id] == nil {
			m.resourceFailure(out, 5)
			return nil
		}
		if m.modifyHeaders[id].owner != uid {
			m.resourceFailure(out, 3)
			return nil
		}
		for _, table := range m.tables {
			for _, entry := range table.entries {
				if entry.modifyHeader == id {
					m.resourceFailure(out, 6)
					return nil
				}
			}
		}
		delete(m.modifyHeaders, id)
		return nil
	}
	if in[12] == 3 && (!m.embedded || uid != 0) || in[12] == 4 && (!m.embedded || !m.eswitchManager) {
		m.resourceFailure(out, 3)
		return nil
	}
	count := int(in[15])
	if !allZero(in[8:12]) || (in[12] != 4 && in[12] != 3 && in[12] != 0 && in[12] != 1) || uid != 0 && in[12] == 3 || !allZero(in[13:15]) || count == 0 || count > 8 || len(in) != 16+8*count {
		m.resourceFailure(out, 3)
		return nil
	}
	actions := make([]metadataSet, 0, count)
	for i := 0; i < count; i++ {
		a := in[16+8*i : 24+8*i]
		action, valid := parseMetadataAction(a)
		// NIC_TX COPY A->C1 (captured in a root action). A comes from SEND/TSO
		// Ethernet-segment metadata, or B at the hairpin RX->TX boundary.
		if in[12] == 1 && binary.BigEndian.Uint64(a) == 0x3049000000520000 {
			action, valid = metadataSet{fromRegisterA: true, dst: 232}, true
		}
		if !valid || in[12] == 3 && (count != 1 || action.copy || action.dst != 236) {
			m.resourceFailure(out, 3)
			return nil
		}
		actions = append(actions, action)
	}
	if in[12] == 3 {
		count := 0
		for _, header := range m.modifyHeaders {
			if header.kind == 3 {
				count++
			}
		}
		if count >= int(m.resourceLimit("max_ingress_metadata", ingressMetadataLimit)) {
			m.resourceFailure(out, 0xf)
			return nil
		}
	}
	for id := uint32(1); id <= m.resourceLimit("max_modify_headers", modifyHeaderLimit); id++ {
		if m.modifyHeaders[id] == nil {
			m.modifyHeaders[id] = &modifyHeader{owner: uid, kind: in[12], actions: actions}
			binary.BigEndian.PutUint32(out[8:12], id)
			return nil
		}
	}
	m.resourceFailure(out, 0xf)
	return nil
}

// Ordinary firmware register actions share their parser with the ConnectX
// models. The HWS adapter below also retains its device-owned execution state.
func metadataRegister(field uint16) (int, bool) { return steering.MetadataRegister(field) }
func parseMetadataAction(a []byte) (metadataSet, bool) {
	action, valid := steering.ParseMetadataAction(a)
	return metadataSet{mask: action.Mask, value: action.Value, dst: action.Destination,
		src: action.Source, srcShift: action.SourceShift, dstShift: action.DestinationShift,
		copy: action.Copy}, valid
}

// The observed HWS COPY C1->B restores full-width software RX metadata.
// B is distinct from both matching fields and the24-bit flow-tag mark.
// Other B operations are unsupported until their contracts are implemented.
func parseHWSMetadataAction(a []byte) (metadataSet, bool) {
	action, valid := hws.ParseMetadataAction(a)
	return metadataSet{mask: action.Mask, value: action.Value, dst: action.Destination, src: action.Source,
		srcShift: action.SourceShift, dstShift: action.DestinationShift, copy: action.Copy,
		fromHashResult: action.FromHashResult, toRegisterB: action.ToRegisterB}, valid
}
