// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0
package model

import (
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"
)

const ruleTraceLimit = 1024

// RuleSubmission pairs bytes at the device boundary with the actual decoder's
// result. This is HWS command logging, not a capture of the DOCA Flow C API.
type RuleSubmission struct {
	Time         time.Time       `json:"time"`
	Sequence     uint64          `json:"sequence"`
	Kind         string          `json:"kind"`
	Owner        uint16          `json:"uid"`
	Resource     uint32          `json:"resource_id"`
	Offset       uint32          `json:"offset"`
	Raw          string          `json:"raw_hex"`
	RawTruncated bool            `json:"raw_truncated,omitempty"`
	Status       string          `json:"status"`
	Error        string          `json:"error,omitempty"`
	Parsed       json.RawMessage `json:"parsed,omitempty"`
}
type ruleTraceLog struct {
	sequence uint64
	records  [ruleTraceLimit]*RuleSubmission
}
type RuleSubmissionLog struct {
	Total   uint64           `json:"total"`
	Evicted uint64           `json:"evicted"`
	Records []RuleSubmission `json:"records"`
}

// ConfigureRuleTrace is called before device event processing. Empty/false
// disables capture; snapshots are read on the same event loop as programming.
func (m *Model) ConfigureRuleTrace(value string, stateEnabled bool) error {
	switch value {
	case "", "false":
		m.ruleTrace = nil
	case "true":
		if !stateEnabled {
			return fmt.Errorf("rule_trace requires state_dump and profiling")
		}
		m.ruleTrace = &ruleTraceLog{}
	default:
		return fmt.Errorf("rule_trace must be true or false")
	}
	return nil
}
func (m *Model) beginRuleSubmission(kind string, owner uint16, id, offset uint32, raw []byte) *RuleSubmission {
	if m.ruleTrace == nil {
		return nil
	}
	l := m.ruleTrace
	l.sequence++
	r := &RuleSubmission{Time: time.Now(), Sequence: l.sequence, Kind: kind, Owner: owner, Resource: id, Offset: offset, Raw: hex.EncodeToString(raw[:min(len(raw), 144)]), RawTruncated: len(raw) > 144, Status: "submitted"}
	l.records[(l.sequence-1)%ruleTraceLimit] = r
	return r
}
func (r *RuleSubmission) parsed(value any) {
	if r == nil {
		return
	}
	b, err := json.Marshal(value)
	if err != nil {
		r.Error = "diagnostic serialization: " + err.Error()
		return
	}
	r.Parsed = b
}
func (m *Model) ruleTraceSnapshot() *RuleSubmissionLog {
	l := m.ruleTrace
	if l == nil {
		return nil
	}
	n := min(l.sequence, ruleTraceLimit)
	out := &RuleSubmissionLog{Total: l.sequence, Evicted: l.sequence - n}
	for seq := l.sequence - n; seq < l.sequence; seq++ {
		r := *l.records[seq%ruleTraceLimit]
		r.Parsed = append(json.RawMessage(nil), r.Parsed...)
		out.Records = append(out.Records, r)
	}
	return out
}

func (m *Model) parsedGTARule(e *hwsEntry, key [44]byte) map[string]any {
	f := &e.flow
	p := map[string]any{"rtc": e.rtcID, "slot": e.slot, "tag_hex": hex.EncodeToString(key[:]), "rtc_context_hex": hex.EncodeToString(e.rtc.context[:]), "stc_base": binary.BigEndian.Uint32(e.rtc.context[32:36]), "action": f.action, "destination_kind": f.kind, "destination": f.destination, "destination_owner": f.destinationOwner, "destination_epoch": f.destinationEpoch, "reparse": f.reparse, "fdb_rx": f.fdbRX, "counter": f.counter, "flow_tag": f.flowTag, "tag": f.tag, "modify_header": f.modifyHeader, "vlan_push": f.vlanPush, "vlan_push2": f.vlanPush2, "branches": f.branches}
	var stcs []map[string]any
	for i, offset := range e.offsets {
		if e.used&(1<<i) == 0 {
			continue
		}
		c := e.stc.actions[offset]
		a := map[string]any{"offset": offset, "position": c[18], "action": c[19], "installed_context_hex": hex.EncodeToString(c[:])}
		if c[19] == 0x85 || c[19] == 0x86 {
			a["owner"] = binary.BigEndian.Uint16(c[32:34])
			a["vport"] = binary.BigEndian.Uint16(c[34:36])
			a["owner_valid"] = c[36]&128 != 0
		}
		stcs = append(stcs, a)
	}
	p["stcs"] = stcs
	if a := f.actionSTE; a != nil {
		p["action_ste"] = map[string]any{"base": a.base, "index": a.index, "pd": a.pd}
	}
	if a := f.metadata; a != nil {
		p["metadata"] = map[string]any{"mask": a.mask, "value": a.value, "dst": a.dst, "src": a.src, "src_shift": a.srcShift, "dst_shift": a.dstShift, "copy": a.copy, "to_register_b": a.toRegisterB, "from_register_a": a.fromRegisterA, "from_hash": a.fromHashResult}
	}
	if a := f.etherType; a != nil {
		p["ether_type"] = map[string]any{"value": a.value, "reparse": a.reparse}
	}
	if a := f.vxlanDecap; a != nil {
		p["vxlan_decap"] = map[string]any{"reparse": a.reparse}
	}
	if a := f.vlanPop; a != nil {
		p["vlan_pop"] = map[string]any{"tags": a.tags, "reparse": a.reparse}
	}
	if a := f.vlanPushHWS; a != nil {
		p["vlan_push_hws"] = map[string]any{"header": a.header, "reparse": a.reparse}
	}
	if a := f.meter; a != nil {
		p["meter"] = map[string]any{"id": a.id, "color_mask": a.colorMask, "index": a.index, "register": a.register}
	}
	// Reference IDs are retained in the raw STCs; offsets below are the resolved
	// decoder results. Pattern/ARG payload contents are outside this log's scope.
	if a := f.pattern; a != nil {
		p["pattern"] = map[string]any{"offset": a.offset}
	}
	if a := f.headerInsert; a != nil {
		p["header_insert"] = map[string]any{"offset": a.offset}
	}
	return p
}
