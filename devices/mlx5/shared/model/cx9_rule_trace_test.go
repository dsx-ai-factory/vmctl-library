//go:build connectx9

// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0
package model

import (
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"testing"
)

func TestRuleTraceRawAndParsedDestination(t *testing.T) {
	m, mem, _, sq, rtc, table := gtaFixture(t)
	if m.ruleTraceSnapshot() != nil {
		t.Fatal("enabled by default")
	}
	if err := m.ConfigureRuleTrace("true", false); err == nil {
		t.Fatal("missing opt-in prerequisites accepted")
	}
	if err := m.ConfigureRuleTrace("true", true); err != nil {
		t.Fatal(err)
	}
	base := binary.BigEndian.Uint32(m.hwsLeaves[resourceKey{hwsRTC, rtc}].context[32:36])
	modify := stcModify(0, base, 1, 0x86, 3, 0)
	owner := uint16(get(m.caps[:], "cmd_hca_cap", "vhca_id"))
	binary.BigEndian.PutUint16(modify[48:50], owner)
	binary.BigEndian.PutUint16(modify[50:52], 0xffff)
	modify[52] = 128
	mustCommand(t, m, 0xa01, modify)
	gtaRoot(t, m, table)
	w := gtaWQE(sq, rtc, 0, false, ethernetFrame())
	postGTA(t, m, mem, sq, w)
	snapshot := m.ruleTraceSnapshot()
	if len(snapshot.Records) != 2 {
		t.Fatalf("records=%+v", snapshot)
	}
	stc, gta := snapshot.Records[0], snapshot.Records[1]
	if stc.Raw != hex.EncodeToString(modify) || gta.Raw != hex.EncodeToString(w) || stc.Status != "committed" || gta.Status != "committed" {
		t.Fatalf("raw/status mismatch: %+v", snapshot)
	}
	var desc struct {
		Owner      uint16
		Vport      uint16
		OwnerValid bool `json:"owner_valid"`
	}
	if err := json.Unmarshal(stc.Parsed, &desc); err != nil {
		t.Fatal(err)
	}
	if desc.Owner != owner || desc.Vport != 65535 || !desc.OwnerValid {
		t.Fatalf("lost destination bits: %+v", desc)
	}
	var flow struct {
		Destination uint32
		Owner       uint16 `json:"destination_owner"`
		STCs        []struct {
			Owner      uint16
			Vport      uint16
			OwnerValid bool `json:"owner_valid"`
		}
	}
	if err := json.Unmarshal(gta.Parsed, &flow); err != nil {
		t.Fatal(err)
	}
	if flow.Destination != 65535 || flow.Owner != 0 {
		t.Fatalf("decoded local destination: %+v", flow)
	}
	found := false
	for _, a := range flow.STCs {
		if a.Vport == 65535 {
			found = true
			if a.Owner != owner || !a.OwnerValid {
				t.Fatal("lost STC flags")
			}
		}
	}
	if !found {
		t.Fatal("missing installed STC")
	}
	// Diagnostics own their raw bytes and snapshots cannot alias later statuses.
	clear(modify)
	clear(w)
	m.ruleTrace.records[0].Status = "changed"
	if snapshot.Records[0].Status != "committed" {
		t.Fatal("snapshot aliases status")
	}
}

func TestRuleTraceRejectAndBound(t *testing.T) {
	m, _, _, _, rtc, _ := gtaFixture(t)
	if err := m.ConfigureRuleTrace("true", true); err != nil {
		t.Fatal(err)
	}
	base := binary.BigEndian.Uint32(m.hwsLeaves[resourceKey{hwsRTC, rtc}].context[32:36])
	in := stcModify(0, base, 1, 0x86, 3, 0)
	in[52] = 1 // reserved owner flag bit
	out := firmware(t, m, 0xa01, in, 16)
	s := m.ruleTraceSnapshot()
	if out[0] == 0 || s.Records[0].Status != "rejected" || s.Records[0].Raw != hex.EncodeToString(in) {
		t.Fatalf("rejection not retained: %+v", s)
	}
	for i := 0; i < ruleTraceLimit+5; i++ {
		m.beginRuleSubmission("test", 0, 0, 0, make([]byte, 200))
	}
	s = m.ruleTraceSnapshot()
	if len(s.Records) != ruleTraceLimit || s.Evicted != 6 || !s.Records[0].RawTruncated || len(s.Records[0].Raw) != 288 {
		t.Fatalf("incorrect retention: total=%d evicted=%d retained=%d", s.Total, s.Evicted, len(s.Records))
	}
}

func TestRuleTracePreparedIsNotCommitted(t *testing.T) {
	m, _, _, sq, rtc, _ := gtaFixture(t)
	if err := m.ConfigureRuleTrace("true", true); err != nil {
		t.Fatal(err)
	}
	commit, err := m.prepareGTA(m.objects[resourceKey{0x904, sq}], gtaWQE(sq, rtc, 0, false, ethernetFrame()))
	if err != nil {
		t.Fatal(err)
	}
	before := m.ruleTraceSnapshot()
	if before.Records[0].Status != "prepared" || len(m.hwsLeaves[resourceKey{hwsRTC, rtc}].entries) != 0 {
		t.Fatal("prepared rule reported installed")
	}
	commit()
	after := m.ruleTraceSnapshot()
	if after.Records[0].Status != "committed" || after.Records[0].Sequence != before.Records[0].Sequence || before.Records[0].Status != "prepared" {
		t.Fatal("commit correlation or snapshot isolation failed")
	}
}
