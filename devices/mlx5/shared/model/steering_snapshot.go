// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"time"
)

// SteeringState is a bounded copy of tables and their installed HWS graph.
// It excludes guest memory and unreferenced allocations. Explicit packet tracing
// additionally includes bounded packet prefixes and metadata.
type SteeringState struct {
	RuleSubmissions *RuleSubmissionLog    `json:"rule_submissions,omitempty"`
	PacketTraces    []PacketSteeringTrace `json:"packet_traces,omitempty"`
	SwitchGUID      string                `json:"switch_guid"`
	Version         int                   `json:"version"`
	FDBRoot         uint32                `json:"fdb_root"`
	TXRoot          uint32                `json:"tx_root"`
	RemoteRoot      uint32                `json:"remote_root"`
	PeerRoot        uint32                `json:"peer_root"`
	Time            time.Time             `json:"time"`
	Plane           uint8                 `json:"plane"`
	VHCA            uint32                `json:"vhca"`
	Root            uint32                `json:"root_table"`
	Truncated       bool                  `json:"truncated"`
	Records         []SteeringRecord      `json:"records"`
}

type SteeringRecord struct {
	Jump             *SteeringJump `json:"action_ste_jump,omitempty"`
	TableKind        byte          `json:"table_kind,omitempty"`
	Vport            uint16        `json:"vport,omitempty"`
	Group            uint32        `json:"group,omitempty"`
	Type             string        `json:"type"`
	ID               uint32        `json:"id"`
	Parent           uint32        `json:"parent,omitempty"`
	Owner            uint16        `json:"uid"`
	Context          string        `json:"context_hex,omitempty"`
	RTCs             [2]uint32     `json:"rtcs,omitempty"`
	Tag              string        `json:"tag_hex,omitempty"`
	Slot             uint32        `json:"slot,omitempty"`
	STCBase          uint32        `json:"stc_base,omitempty"`
	STCs             []SteeringSTC `json:"stcs,omitempty"`
	Action           uint64        `json:"action,omitempty"`
	Destination      uint32        `json:"destination"`
	DestinationOwner uint16        `json:"destination_owner"`
	Kind             byte          `json:"destination_kind"`
}

// SteeringJump preserves the indexed action target and validation result.
type SteeringJump struct {
	Base  uint32 `json:"ste_base"`
	Index uint32 `json:"index"`
	PD    uint32 `json:"pd"`
	RTC   uint32 `json:"target_rtc"`
	Slot  uint32 `json:"target_slot"`
	Error string `json:"error,omitempty"`
}

type SteeringSTC struct {
	Offset     uint32 `json:"offset"`
	Context    string `json:"context_hex"`
	Action     byte   `json:"action"`
	Owner      uint16 `json:"owner"`
	Vport      uint16 `json:"vport"`
	OwnerValid bool   `json:"owner_valid"`
}

// SteeringSnapshot must run on the model's serialized device event loop.
// DestinationOwner zero means local/implicit; inspect the raw STC owner-valid
// field to distinguish an explicit local owner from an omitted owner.
func (m *Model) SteeringSnapshot(limit int) SteeringState {
	if limit < 1 {
		limit = 1
	}
	if limit > 2048 {
		limit = 2048
	}
	s := SteeringState{RuleSubmissions: m.ruleTraceSnapshot(), PacketTraces: m.packetTraceSnapshot(), Version: 4, SwitchGUID: fmt.Sprintf("%016x", get(m.port.context[:], "nic_vport_context", "system_image_guid")), FDBRoot: m.fdbRoot, TXRoot: m.txRoot, RemoteRoot: m.remoteRoot, PeerRoot: m.peerRoot, Time: time.Now().UTC(), Plane: m.plane, VHCA: get32(m.caps[:], "cmd_hca_cap", "vhca_id"), Root: m.rootTable}
	add := func(r SteeringRecord) bool {
		if len(s.Records) >= limit {
			s.Truncated = true
			return false
		}
		s.Records = append(s.Records, r)
		return true
	}

	seenRTCs := make(map[uint32]bool)
	seenEntries := make(map[*hwsEntry]bool)
	emitRTC := func(rid, parent uint32, rtc *hwsLeaf) bool {
		if seenRTCs[rid] {
			return true
		}
		seenRTCs[rid] = true
		if !add(SteeringRecord{Type: "rtc", ID: rid, Parent: parent, Owner: rtc.owner, Context: hex.EncodeToString(rtc.context[:])}) {
			return false
		}
		did := binary.BigEndian.Uint32(rtc.context[28:32])
		def := m.rtcDefiner(rtc.owner, did)
		if def != nil {
			return add(SteeringRecord{Type: "definer", ID: did, Parent: rid, Owner: def.owner, Context: hex.EncodeToString(def.context[:])})
		}
		return true
	}
	var emitEntry func(*hwsEntry, string) bool
	emitEntry = func(e *hwsEntry, tag string) bool {
		if seenEntries[e] {
			return true
		}
		seenEntries[e] = true
		if !emitRTC(e.rtcID, 0, e.rtc) {
			return false
		}
		r := SteeringRecord{Type: "hws_entry", Parent: e.rtcID, Owner: e.rtc.owner, Tag: tag, Slot: e.slot, STCBase: binary.BigEndian.Uint32(e.rtc.context[32:36]), Action: e.flow.action, Destination: e.flow.destination, DestinationOwner: e.flow.destinationOwner, Kind: e.flow.kind}
		for i, offset := range e.offsets {
			if e.used&(1<<i) == 0 {
				continue
			}
			c, ok := e.stc.actions[offset]
			if !ok {
				continue
			}
			stc := SteeringSTC{Offset: offset, Context: hex.EncodeToString(c[:]), Action: c[19]}
			// These parameter bytes describe an owner/vport only for destinations.
			if c[19] == 0x85 || c[19] == 0x86 {
				stc.Owner = binary.BigEndian.Uint16(c[32:34])
				stc.Vport = binary.BigEndian.Uint16(c[34:36])
				stc.OwnerValid = c[36]&128 != 0
			}
			r.STCs = append(r.STCs, stc)
		}
		var target *hwsEntry
		if j := e.flow.actionSTE; j != nil {
			r.Jump = &SteeringJump{Base: j.base, Index: j.index, PD: j.pd}
			if _, err := m.lookupActionSTE(j); err != nil {
				r.Jump.Error = err.Error()
			} else {
				target = j.pool.slots[j.index]
				r.Jump.RTC = target.rtcID
				r.Jump.Slot = target.slot
			}
		}
		if !add(r) {
			return false
		}
		if target != nil {
			return emitEntry(target, "")
		}
		return true
	}
	for port, root := range m.ingressRoots {
		if !add(SteeringRecord{Type: "ingress_root", ID: root, Parent: uint32(port)}) {
			return s
		}
	}
	for port, root := range m.egressRoots {
		if !add(SteeringRecord{Type: "egress_root", ID: root, Parent: uint32(port)}) {
			return s
		}
	}
	for id, t := range m.tables {
		if !add(SteeringRecord{Type: "table", ID: id, Owner: t.owner, Context: hex.EncodeToString(t.context), RTCs: t.rtcs, TableKind: t.kind, Vport: t.vport}) {
			return s
		}
		for gid, g := range t.groups {
			if !add(SteeringRecord{Type: "group_mask", ID: gid, Parent: id, Context: hex.EncodeToString(g.mask)}) {
				return s
			}
		}
		for index, e := range t.entries {
			if !add(SteeringRecord{Type: "flow", ID: index, Parent: id, Owner: t.owner, Group: e.group, Context: hex.EncodeToString(e.value), Action: e.action, Destination: e.destination, DestinationOwner: e.destinationOwner, Kind: e.kind}) {
				return s
			}
		}
		for _, rid := range t.rtcs {
			if rid == 0 {
				continue
			}
			rtc := m.hwsLeaves[resourceKey{hwsRTC, rid}]
			if rtc == nil {
				continue
			}
			if !emitRTC(rid, id, rtc) {
				return s
			}
			for tag, e := range rtc.entries {
				if !emitEntry(e, hex.EncodeToString(tag[:])) {
					return s
				}
			}
			for _, e := range rtc.indexed {
				if !emitEntry(e, "") {
					return s
				}
			}
		}
	}
	return s
}
