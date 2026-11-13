//go:build connectx9

// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"testing"
)

func TestSteeringSnapshotInstalledDestination(t *testing.T) {
	m, mem, _, sq, rtc, table := gtaFixture(t)
	base := binary.BigEndian.Uint32(m.hwsLeaves[resourceKey{hwsRTC, rtc}].context[32:36])
	modify := stcModify(0, base, 1, 0x86, 3, 0)
	owner := uint16(get(m.caps[:], "cmd_hca_cap", "vhca_id"))
	binary.BigEndian.PutUint16(modify[48:50], owner)
	modify[52] = 128
	mustCommand(t, m, 0xa01, modify)
	gtaRoot(t, m, table)
	postGTA(t, m, mem, sq, gtaWQE(sq, rtc, 0, false, ethernetFrame()))
	snapshot := m.SteeringSnapshot(256)
	if snapshot.Truncated || snapshot.FDBRoot != table {
		t.Fatalf("snapshot root/truncation: %+v", snapshot)
	}
	found := false
	for _, r := range snapshot.Records {
		if r.Type == "hws_entry" {
			for _, stc := range r.STCs {
				if stc.Action == 0x86 {
					found = true
					if stc.Owner != owner || !stc.OwnerValid || stc.Vport != 0 {
						t.Fatalf("destination: %+v", stc)
					}
				}
			}
		}
	}
	if !found {
		t.Fatal("installed terminal STC missing")
	}
	before, _ := json.Marshal(snapshot)
	m.hwsLeaves[resourceKey{hwsSTC, base}].actions[1] = [128]byte{}
	after, _ := json.Marshal(snapshot)
	if !bytes.Equal(before, after) {
		t.Fatal("snapshot aliases mutable model state")
	}
	small := m.SteeringSnapshot(1)
	if !small.Truncated || len(small.Records) != 1 {
		t.Fatalf("limit not enforced: %+v", small)
	}
}

// Indirect action RTCs need not be bound to any flow table. Snapshot traversal
// must follow their STE slots, including cycles, without scanning every pool.
func TestSteeringSnapshotIndirectActionTarget(t *testing.T) {
	m, mem, _, sq, rid, table := gtaFixture(t)
	gtaRoot(t, m, table)
	postGTA(t, m, mem, sq, gtaWQE(sq, rid, 0, false, ethernetFrame()))
	rtc := m.hwsLeaves[resourceKey{hwsRTC, rid}]
	var source *hwsEntry
	for _, e := range rtc.entries {
		source = e
		break
	}
	if source == nil {
		t.Fatal("missing fixture entry")
	}
	actionRTC := &hwsLeaf{owner: rtc.owner, context: rtc.context}
	actionRTC.context[16] = (actionRTC.context[16] & 0x3f) | 0x40
	actionRTC.context[21] = 0
	m.hwsLeaves[resourceKey{hwsRTC, 99}] = actionRTC
	target := *source
	target.rtc = actionRTC
	target.rtcID = 99
	target.slot = 7
	pool := &hwsLeaf{slots: map[uint32]*hwsEntry{7: &target}}
	m.hwsLeaves[resourceKey{hwsSTE, 0x40000}] = pool
	jump := &actionSTEJump{base: 0x40000, index: 7, pd: binary.BigEndian.Uint32(actionRTC.context[16:20]) & 0xffffff, pool: pool}
	source.flow.actionSTE = jump
	target.flow.actionSTE = jump // Deliberate cycle: dump must terminate and deduplicate.
	snapshot := m.SteeringSnapshot(100)
	targets, jumps := 0, 0
	for _, r := range snapshot.Records {
		if r.Type == "hws_entry" && r.Parent == 99 {
			targets++
			if r.Slot != 7 {
				t.Fatal("wrong target slot")
			}
		}
		if r.Jump != nil {
			jumps++
			if r.Jump.Error != "" || r.Jump.Index != 7 || r.Jump.RTC != 99 {
				t.Fatalf("bad jump: %+v", r.Jump)
			}
		}
	}
	if targets != 1 || jumps != 2 || snapshot.Truncated {
		t.Fatalf("targets=%d jumps=%d truncated=%v", targets, jumps, snapshot.Truncated)
	}
	jump.index = 8
	bad := m.SteeringSnapshot(100)
	found := false
	for _, r := range bad.Records {
		if r.Jump != nil {
			found = true
			if r.Jump.Error == "" {
				t.Fatal("missing invalid-target diagnostic")
			}
		}
	}
	if !found {
		t.Fatal("invalid jump omitted")
	}
}
