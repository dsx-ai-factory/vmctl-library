// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package model

import (
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/NVIDIA/vmctl/devices/mlx5/shared/hws"
	"github.com/NVIDIA/vmctl/internal/diagnostic"
)

// modifySTC implements NEW_STC descriptor replacement, not packet execution.
// OFED hws/{prm.h,cmd.c,action.c} define the selector, action offsets and
// parameter layouts. RTC binding and WQE execution are separate interfaces.
func (m *Model) modifySTC(leaf *hwsLeaf, offset uint32, in, out []byte) (resultErr error) {
	var audit *RuleSubmission
	if m.ruleTrace != nil {
		var id uint32
		if len(in) >= 12 {
			id = binary.BigEndian.Uint32(in[8:12])
		}
		audit = m.beginRuleSubmission("stc", leaf.owner, id, offset, in)
		defer func() {
			if resultErr != nil {
				audit.Status = "rejected"
				audit.Error = resultErr.Error()
			} else if len(out) > 0 && out[0] != 0 {
				audit.Status = "rejected"
				if audit.Error == "" {
					audit.Error = fmt.Sprintf("firmware status=%d", out[0])
				}
			} else {
				audit.Status = "committed"
			}
		}()
	}

	if len(in) != 144 || offset >= leaf.count {
		m.resourceFailure(out, 3)
		return nil
	}
	descriptor, err := hws.DecodeSTC(leaf.context[17], in[16:])
	if err != nil {
		if audit != nil {
			audit.Error = err.Error()
		}
		m.traceValidationError(err)
		var rejected *hws.DescriptorError
		if !errors.As(err, &rejected) {
			return &diagnostic.Error{Code: diagnostic.CodeInternal, Summary: "mlx5 STC decoding failed", Cause: err}
		}
		m.resourceFailure(out, rejected.Status)
		return nil
	}
	if audit != nil {
		parsed := map[string]any{"action": descriptor.Action, "position": descriptor.Position, "direction": descriptor.Direction, "target": descriptor.Target, "parameter_hex": fmt.Sprintf("%x", descriptor.Parameter), "context_hex": fmt.Sprintf("%x", descriptor.Context)}
		if descriptor.Action == 0x85 || descriptor.Action == 0x86 {
			parsed["owner"] = binary.BigEndian.Uint16(descriptor.Parameter[:2])
			parsed["vport"] = binary.BigEndian.Uint16(descriptor.Parameter[2:4])
			parsed["owner_valid"] = descriptor.Parameter[4]&128 != 0
		}
		audit.parsed(parsed)
	}
	action, position, target := descriptor.Action, descriptor.Position, descriptor.Target
	param := descriptor.Parameter[:]
	switch action {
	case 0x80:
		if err := m.validateActionSTEJump(leaf.owner, descriptor.Direction, position, param); err != nil {
			m.traceValidationError(err)
			m.resourceFailure(out, 3)
			return nil
		}
	case 0x12:
		object := m.meters[target]
		if object == nil || object.owner != leaf.owner {
			m.resourceFailure(out, 3)
			return nil
		}
	case 0x0b:
		if param[0] == 0x48 && !m.validHeaderInsertBinding(leaf.owner, binary.BigEndian.Uint32(param[4:8]), 0, uint32(param[3])*2, nil) {
			m.resourceFailure(out, 3)
			return nil
		}
	case 0x0e:
		if !m.validPatternBinding(leaf.owner, target, binary.BigEndian.Uint32(param[4:8]), 0, nil) {
			m.resourceFailure(out, 3)
			return nil
		}
	case 0x87:
		table := m.tables[target]
		if table == nil || table.owner != leaf.owner || table.kind != 4 || table.vport != 0 || !table.rtc {
			m.resourceFailure(out, 3)
			return nil
		}
	case 0x82:
		table := m.tables[target]
		if table == nil || (table.owner != leaf.owner && !m.sharedAnchorTarget(leaf.owner, table) && !m.kernelHWSFDBTarget(leaf.owner, table)) || table.kind != hwsFlowTableKind(descriptor.Direction) {
			if m.ResourceTrace != nil {
				owner, kind, vport := uint16(0), byte(0), uint16(0)
				if table != nil {
					owner, kind, vport = table.owner, table.kind, table.vport
				}
				m.traceValidationError(fmt.Errorf("STC table jump target=%#x exists=%t stc_owner=%d table_owner=%d direction=%#x expected_kind=%d table_kind=%d vport=%d shared=%t", target, table != nil, leaf.owner, owner, descriptor.Direction, hwsFlowTableKind(descriptor.Direction), kind, vport, m.sharedAnchorTarget(leaf.owner, table)))
			}
			m.resourceFailure(out, 3)
			return nil
		}
	case 0x81:
		tir := m.objects[resourceKey{0x900, target}]
		if tir == nil || tir.owner != leaf.owner || !m.tirReceiveOwned(tir, leaf.owner, 0, false) {
			m.resourceFailure(out, 3)
			return nil
		}
	case 0x85, 0x86:
		var setup flowEntry
		if !m.validSTCDestination(action, param) && !m.bindKernelSTCSetup(&setup, descriptor.Context, leaf.owner) {
			m.resourceFailure(out, 3)
			return nil
		}
	case 0x14:
		counter := m.flowCounters[target]
		if counter == nil || counter.owner != leaf.owner {
			m.resourceFailure(out, 3)
			return nil
		}
	}
	if m.activeSTC(leaf, offset) {
		if leaf.actions[offset] == descriptor.Context {
			return nil
		}
		var err error
		old := leaf.actions[offset]
		var retireSlots uint8
		if old[19] == 0x80 && old[18] == 3 {
			// An indexed action-table jump can be retired only to DROP.
			// Clear the cached jump and pin its slot until rule deletion.
			retireSlots = 1 << 1
		} else if old[19] == 8 && old[18] == 5 {
			retireSlots = 1 << 2
		} else if old[19] == 0x0b && old[18] == 6 && old[32] == 0x48 && old[33] == 0 && old[34] == 0 && (old[35] == hws.GREHeaderInsertSize/2 || old[35] == hws.GRETaggedHeaderInsertSize/2) && allZero(old[40:48]) {
			// Captured 42/46-byte keyed GRE insertion retirement. Keep other
			// insertion shapes and arbitrary live replacements pinned.
			retireSlots = 1 << 3
		} else if old[19] == 9 && old[18] == 5 && old[32] == 0x58 && old[33] == 0 && old[34] == 0x13 && allZero(old[35:48]) {
			// DOCA retires packet-start -> inner-MAC decapsulation before
			// deleting every referencing rule. Retire DW5 users to DROP,
			// preserving counters and pinning the slot until rule deletion.
			retireSlots = 1 << 2
		} else if old[19] == 0x0b && old[18] == 6 && binary.BigEndian.Uint32(old[32:36]) == 0x44000602 && allZero(old[36:48]) {
			// Inline packet-start +12-byte VLAN insertion occupies DW6.
			// DOCA retires it to DROP before deleting all referencing rules.
			retireSlots = 1 << 3
		} else if old[19] == 6 && old[18] == 6 {
			// Captured inline IPv4, TTL and UDP port SET retirement. Metadata SET,
			// other packet fields and arbitrary live edits remain pinned.
			field := binary.BigEndian.Uint16(old[32:34])
			word := binary.BigEndian.Uint32(old[32:36])
			udpPort := (word == 0x100b0010 || word == 0x100c0010) && binary.BigEndian.Uint32(old[36:40]) == 0xffff && allZero(old[40:48])
			if udpPort || field == 0x1015 || field == 0x1016 || binary.BigEndian.Uint32(old[32:36]) == 0x100a0008 && binary.BigEndian.Uint32(old[36:40]) == 0xff && allZero(old[40:48]) {
				retireSlots = 1 << 3
			}
		}
		if retireSlots != 0 && descriptor.Action == 0x83 && descriptor.Position == 3 && old[17] == descriptor.Direction && (old[17] == 0xa || old[17] == 0xb || old[17] == 0xc) {
			err = m.retireActivePacketEditSTC(leaf, offset, retireSlots)
		} else {
			err = m.replaceActiveSTCTerminal(leaf, offset, descriptor.Context)
		}
		if err != nil {
			m.traceValidationError(err)
			m.resourceFailure(out, 6)
			return nil
		}
	}
	leaf.actions[offset] = descriptor.Context
	return nil
}

// DOCA changes live FDB destination actions to DROP when a port is removed and
// reuses the STC when it is added again. Entries cache their decoded terminal
// action, so publish the validated replacement to every referencing rule too.
// Inline edits, counters, TIRs and indexed action-STE jumps remain pinned.
func (m *Model) replaceActiveSTCTerminal(leaf *hwsLeaf, offset uint32, next [128]byte) error {
	old := leaf.actions[offset]
	terminal := func(action byte) bool {
		return action == 0x82 || action == 0x83 || action == 0x85 || action == 0x86
	}
	if old[18] != 3 || old[16] != next[16] || old[17] != next[17] || old[18] != next[18] ||
		old[17] != 0xa && old[17] != 0xb && old[17] != 0xc || !terminal(old[19]) || !terminal(next[19]) {
		return fmt.Errorf("active STC update requires compatible FDB terminal actions: uid=%d offset=%d old=%x new=%x", leaf.owner, offset, old, next)
	}
	entries := m.referencingSTCEntries(leaf, offset, 1<<1)
	if len(entries) == 0 {
		return fmt.Errorf("active STC has no published referencing rule: uid=%d offset=%d", leaf.owner, offset)
	}
	action, kind, target := uint64(4), byte(0), uint32(0)
	switch next[19] {
	case 0x82:
		kind, target = 1, binary.BigEndian.Uint32(next[32:36])
	case 0x83:
		action = 2
	case 0x85:
		target = uint32(binary.BigEndian.Uint16(next[34:36]))
	case 0x86:
		target = 0xffff
	}
	bound := flowEntry{kind: kind, destination: target}
	if (next[19] == 0x85 || next[19] == 0x86) && !m.bindSTCOwner(&bound, next, leaf.owner) {
		return fmt.Errorf("foreign STC target is unavailable")
	}
	for entry := range entries {
		if entry.retired {
			continue
		}
		entry.flow.action = action | entry.flow.action&8 // Preserve the rule's counter.
		entry.flow.kind, entry.flow.destination = kind, target
		entry.flow.destinationOwner, entry.flow.targetLease, entry.flow.foreignGeneration = bound.destinationOwner, bound.targetLease, bound.foreignGeneration
		entry.flow.kernelMultiportSetup, entry.flow.multiportSetupSession = bound.kernelMultiportSetup, bound.multiportSetupSession
	}
	return nil
}

// stcReferences pins existing firmware objects across all allocated STC slots.
// Future RTC -> STC references must similarly prevent deleting a live range.
func (m *Model) stcReferences(action byte, base, count uint32) bool {
	for key, leaf := range m.hwsLeaves {
		if key.kind != hwsSTC || key.id%leaf.count != 0 {
			continue
		}
		for _, ctx := range leaf.actions {
			target := binary.BigEndian.Uint32(ctx[32:36])
			if ctx[19] == action && target >= base && target-base < count {
				return true
			}
		}
	}
	return false
}

// OFED hws/prm.h stc_ste_param_vport: owner VHCA (16), vport (16),
// owner-valid (1), reserved (95). Foreign wire destinations require an active
// sibling transport; other foreign vports remain unsupported.
// OFED action.c converts FDB ALLOW to the manager's exact vport identity;
// it converts an uplink vport to action 0x86 with vport zero in BOTH FDB
// directions. Do not reinterpret host PF zero as "self" or accept 0xffff
// via 0x85: those would defeat the driver's explicit direction fixups.
func (m *Model) validSTCDestination(action byte, param []byte) bool {
	owner := binary.BigEndian.Uint16(param[:2])
	port := binary.BigEndian.Uint16(param[2:4])
	local := uint16(get(m.caps[:], "cmd_hca_cap", "vhca_id") & 0xffff)
	if param[4]&0x7f != 0 || !allZero(param[5:]) ||
		param[4]&0x80 == 0 && owner != 0 && owner != local {
		return false
	}
	if param[4]&0x80 != 0 && owner != local {
		if m.multiportForward != nil {
			target := uint32(port)
			if action == 0x86 {
				if port != 0 && port != 0xffff {
					return false
				}
				target = uplinkVport
			} else if action != 0x85 || port == 0xffff {
				return false
			}
			return m.siblingSwitchOwner(owner) && m.multiportForward.link.MultiportTarget(true, target) != 0
		}
		return action == 0x86 && (port == 0 || port == 0xffff) && m.validRemoteDestination(uplinkVport, owner) || action == 0x85 && port != uplinkVport && m.validRemoteDestination(uint32(port), owner)
	}
	if action == 0x86 {
		// Public DPDK clears the port; live nv_hws preserves WIRE_PORT.
		return port == 0 || port == 0xffff
	}
	return port != 0xffff && m.switchVportExists(port)
}

func (m *Model) stcReferencesVport(port uint16) bool {
	for key, leaf := range m.hwsLeaves {
		if key.kind != hwsSTC || key.id%leaf.count != 0 {
			continue
		}
		for _, ctx := range leaf.actions {
			if ctx[19] == 0x85 && binary.BigEndian.Uint16(ctx[34:36]) == port && (ctx[36]&0x80 == 0 || uint64(binary.BigEndian.Uint16(ctx[32:34])) == get(m.caps[:], "cmd_hca_cap", "vhca_id")) {
				return true
			}
		}
	}
	return false
}

// DOCA retires indexed action jumps, VLAN edits, decapsulation and IPv4 SET actions before
// all referencing rules are removed. Replace these validated FDB packet edits by DROP
// and preserving counters. The slot remains pinned until those rules disappear.
func (m *Model) retireActivePacketEditSTC(leaf *hwsLeaf, offset uint32, slots uint8) error {
	entries := m.referencingSTCEntries(leaf, offset, slots)
	if len(entries) == 0 {
		return fmt.Errorf("active packet-edit STC has no published referencing rule: uid=%d offset=%d", leaf.owner, offset)
	}
	for entry := range entries {
		entry.retired = true
		entry.flow = flowEntry{action: 2 | entry.flow.action&8, counter: entry.flow.counter}
	}
	return nil
}

func (m *Model) referencingSTCEntries(leaf *hwsLeaf, offset uint32, slots uint8) map[*hwsEntry]struct{} {
	entries := make(map[*hwsEntry]struct{})
	for key, rtc := range m.hwsLeaves {
		if key.kind != hwsRTC {
			continue
		}
		collect := func(entry *hwsEntry) {
			if entry.stc != leaf {
				return
			}
			for slot, selected := range entry.offsets {
				if entry.used&slots&(1<<slot) != 0 && selected == offset {
					entries[entry] = struct{}{}
					return
				}
			}
		}
		for _, entry := range rtc.entries {
			collect(entry)
		}
		for _, entry := range rtc.indexed {
			collect(entry)
		}
	}
	return entries
}

func (m *Model) bindSTCOwner(entry *flowEntry, ctx [128]byte, uid uint16) bool {
	owner := binary.BigEndian.Uint16(ctx[32:34])
	if ctx[36]&0x80 != 0 && uint64(owner) != get(m.caps[:], "cmd_hca_cap", "vhca_id") {
		return m.bindForeignDestination(entry, owner) || m.bindKernelSTCSetup(entry, ctx, uid)
	}
	entry.destinationOwner, entry.targetLease, entry.foreignGeneration = 0, 0, 0
	return true
}

// Kernel peer discovery programs HWS destinations before it can create LAG.
// Bind the same dormant, session-scoped authority as classic kernel FDB setup.
// Userspace destinations and foreign table jumps still require an active LAG.
func (m *Model) bindKernelSTCSetup(entry *flowEntry, ctx [128]byte, uid uint16) bool {
	if uid != 0 || (ctx[19] != 0x85 && ctx[19] != 0x86) || ctx[18] != 3 ||
		(ctx[17] != 0xa && ctx[17] != 0xb && ctx[17] != 0xc) ||
		ctx[36] != 0x80 || !allZero(ctx[37:48]) {
		return false
	}
	port := uint32(binary.BigEndian.Uint16(ctx[34:36]))
	if ctx[19] == 0x86 {
		if port != 0 && port != uplinkVport {
			return false
		}
		port = uplinkVport
	} else if port == uplinkVport {
		return false
	}
	candidate := flowEntry{action: 4, destination: port}
	if !m.bindMultiportKernelSetup(&candidate, binary.BigEndian.Uint16(ctx[32:34]), &flowTable{owner: uid}) {
		return false
	}
	entry.destinationOwner, entry.targetLease, entry.foreignGeneration = candidate.destinationOwner, candidate.targetLease, candidate.foreignGeneration
	entry.kernelMultiportSetup, entry.multiportSetupSession = candidate.kernelMultiportSetup, candidate.multiportSetupSession
	return true
}
