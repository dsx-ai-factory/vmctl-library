// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package model

import (
	"encoding/binary"
	"fmt"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/ethernet"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/hws"

	"github.com/NVIDIA/vmctl/internal/diagnostic"
)

// A valid GTA request may fail its table operation without invalidating the SQ.
// HWS send.c consumes bit31 and syndrome bits0..1 in a request CQE byte count:
// 1 = SET_FLOW_FAIL, 2 = DISABLE_FLOW_FAIL.
type gtaOperationError uint32

func (s gtaOperationError) Error() string {
	return fmt.Sprintf("GTA operation failed: status=%#x", uint32(s))
}

// OFED hws/send.h: control(16), GTA control(48), STE data(64). Only single
// hash-indexed SELECT tags, by-offset/hash-split slots, and default NOP slots
// plus DROP/local HIT execute.
// Storage is bounded by the shared STE allocation; no ICM addresses are exposed.
type hwsEntry struct {
	rtc     *hwsLeaf
	rtcID   uint32
	slot    uint32
	stc     *hwsLeaf
	offsets [5]uint32
	used    uint8
	retired bool // A live action was retired to DROP; only rule replacement can revive it.
	flow    flowEntry
}

// OFED definer.c reverses DW0..5 into regular tag bytes20..0 and BYTE0..7
// into bytes31..24. Jumbo mask bytes and unknown masked parser fields fail.
func (m *Model) selectTag(def *hwsLeaf, match [512]byte) ([44]byte, error) {
	return m.selectTagFormat(def, match, 4)
}

// Defer mutation until CQ ownership publication, so a failed CQ DMA cannot
// install a rule without consuming its WQE. No guest DMA occurs in commit.
func (m *Model) prepareGTA(sq *nicObject, w []byte) (commit func(), prepareErr error) {
	var audit *RuleSubmission
	if m.ruleTrace != nil {
		var rtc, index uint32
		if len(w) >= 20 {
			rtc = binary.BigEndian.Uint32(w[12:16])
			index = binary.BigEndian.Uint32(w[16:20]) & 0xfffffff
		}
		audit = m.beginRuleSubmission("gta", sq.owner, rtc, index, w)
		defer func() {
			if prepareErr != nil {
				audit.Status = "rejected"
				audit.Error = prepareErr.Error()
				return
			}
			audit.Status = "prepared"
			apply := commit
			commit = func() { apply(); audit.Status = "committed" }
		}()
	}

	if len(w) != 128 || !allZero(w[40:64]) || !allZero(w[68:80]) {
		return nil, gtaValidationError(sq.owner, w, "invalid WQE length or reserved fields")
	}
	if m.ResourceTraceAll && m.ResourceTrace != nil {
		m.ResourceTrace("mlx5 gta-program uid=%d wqe=%x", sq.owner, w)
	}
	opIndex := binary.BigEndian.Uint32(w[16:20])
	op, index := opIndex>>28, opIndex&0xfffffff
	if op > 1 {
		return nil, gtaValidationError(sq.owner, w, "unsupported GTA opcode")
	}
	rtc := m.hwsLeaves[resourceKey{hwsRTC, binary.BigEndian.Uint32(w[12:16])}]
	if rtc == nil || rtc.owner != sq.owner || binary.BigEndian.Uint32(rtc.context[16:20])&0xffffff != get32(sq.context[48:], "wq", "pd") {
		return nil, gtaValidationError(sq.owner, w, "RTC missing, owned by another UID, or bound to a different PD")
	}
	if err := m.validateRTC(sq.owner, rtc.context[:]); err != nil {
		return nil, fmt.Errorf("prepare GTA RTC id=%d owner=%d: %w", binary.BigEndian.Uint32(w[12:16]), sq.owner, err)
	}
	def := m.rtcDefiner(rtc.owner, binary.BigEndian.Uint32(rtc.context[28:32]))
	var validationMatch [512]byte
	set(validationMatch[64:], "fte_match_set_misc", "source_port", uint64(m.managerVport()))
	if _, err := m.selectTagFormat(def, validationMatch, rtc.context[24]); err != nil {
		return nil, fmt.Errorf("prepare GTA RTC=%d definer=%d owner=%d\n  RTC descriptor: %x\n  WQE control and actions: %x\n  selector error: %w", binary.BigEndian.Uint32(w[12:16]), binary.BigEndian.Uint32(rtc.context[28:32]), sq.owner, rtc.context[:], w[:96], err)
	}
	var key [44]byte
	for i := 0; i < 32; i++ {
		key[i] = w[96+i] & def.context[96+i]
	}
	jumbo := rtc.context[24] == 5
	if jumbo {
		for i := 0; i < 12; i++ {
			key[32+i] = w[84+i] & def.context[84+i]
		}
	}
	ste := m.hwsLeaves[resourceKey{hwsSTE, binary.BigEndian.Uint32(rtc.context[36:40])}]
	direct := rtc.context[16]&0xc0 == 0x40
	start := binary.BigEndian.Uint32(rtc.context[40:44])
	count := uint32(1) << (rtc.context[22] + rtc.context[23])
	if direct && index >= count || !direct && index != 0 {
		return nil, gtaValidationError(sq.owner, w, "invalid table index")
	}
	old := rtc.entries[key]
	if direct {
		old = rtc.indexed[index]
		// An overlapping RTC must not replace storage owned by another graph.
		if occupied := ste.slots[start+index]; occupied != nil && occupied != old {
			return nil, gtaValidationError(sq.owner, w, "STE slot belongs to another RTC")
		}
	}
	if op != 0 {
		if !allZero(w[20:40]) || !allZero(w[64:68]) || !allZero(w[80:84]) || !jumbo && !allZero(w[84:96]) {
			return nil, gtaValidationError(sq.owner, w, "invalid delete descriptor")
		}
		if old == nil {
			return nil, gtaOperationError(0x80000002)
		}
		if audit != nil {
			audit.parsed(map[string]any{"operation": "delete", "rtc": old.rtcID, "slot": old.slot, "tag_hex": fmt.Sprintf("%x", key)})
		}
		return func() {
			m.untrackHWSRQT(old)
			m.untrackSTC(old)
			if direct {
				delete(rtc.indexed, index)
			} else {
				delete(rtc.entries, key)
			}
			delete(ste.slots, old.slot)
		}, nil
	}
	stc := m.hwsLeaves[resourceKey{hwsSTC, binary.BigEndian.Uint32(rtc.context[32:36])}]
	entry := &hwsEntry{stc: stc, rtc: rtc, rtcID: binary.BigEndian.Uint32(w[12:16])}
	entry.flow.reparse = rtc.context[16]&0x30 == 0x10
	combo := binary.BigEndian.Uint32(w[20:24]) >> 29
	for i, pos := range []byte{0, 3, 5, 6, 7} {
		if jumbo && i >= 2 {
			if !allZero(w[28:40]) {
				return nil, gtaValidationError(sq.owner, w, "jumbo STE has inline action indices")
			}
			break
		}
		if i == 4 && (entry.flow.etherType != nil || entry.flow.metadata != nil || entry.flow.pattern != nil || entry.flow.headerInsert != nil || entry.flow.vlanPushHWS != nil || entry.flow.meter != nil) {
			if !allZero(w[36:40]) {
				return nil, gtaValidationError(sq.owner, w, "DW7 must be zero for combined edit")
			}
			continue // SET consumes DW6+DW7; there is no DW7 STC.
		}
		offset := binary.BigEndian.Uint32(w[20+i*4 : 24+i*4])
		if i == 0 {
			if jumbo && combo != 1 || !jumbo && combo != 4 && combo != 3 {
				return nil, gtaValidationError(sq.owner, w, "unsupported action combination")
			}
			offset &= (1 << 29) - 1
		}
		if offset >= stc.count {
			return nil, gtaValidationError(sq.owner, w, "STC offset exceeds allocation")
		}
		ctx, ok := stc.actions[offset]
		if !ok || ctx[18] != pos || ctx[17] != rtc.context[25] {
			return nil, gtaValidationError(sq.owner, w, "STC action missing or position/direction mismatch")
		}
		entry.offsets[i] = offset
		entry.used |= 1 << i
		if i == 0 && ctx[19] == 0x14 {
			// action.c setter_ctrl_ctr supplies a counter offset in STE DW0.
			// It is relative to the STC's counter ID, within the same bulk.
			if rtc.context[25] == 0 {
				return nil, gtaValidationError(sq.owner, w, "NIC_RX counter action unsupported")
			} // RX accounting is not implemented here.
			target := binary.BigEndian.Uint32(ctx[32:36])
			base := m.flowCounters[target]
			delta := binary.BigEndian.Uint32(w[64:68])
			if base == nil || base.owner != rtc.owner || target < base.base || target-base.base >= base.count || delta >= base.count-(target-base.base) {
				return nil, gtaValidationError(sq.owner, w, "counter base, owner, or offset invalid")
			}
			counter := m.flowCounters[target+delta]
			pd := binary.BigEndian.Uint32(rtc.context[16:20]) & 0xffffff
			if counter == nil || counter.owner != rtc.owner || counter.base != base.base || counter.pd != 0 && counter.pd != pd {
				return nil, gtaValidationError(sq.owner, w, "selected counter owner, allocation, or PD mismatch")
			}
			entry.flow.counter = target + delta
			continue
		}
		if i == 2 && ctx[19] == 9 {
			if !allZero(w[84:88]) {
				return nil, gtaValidationError(sq.owner, w, "VXLAN decapsulation requires zero inline operand")
			}
			entry.flow.vxlanDecap = &vxlanDecapEdit{reparse: ctx[16] == 2}
			continue
		}
		if i == 2 && ctx[19] == 8 {
			if !allZero(w[84:88]) {
				return nil, gtaValidationError(sq.owner, w, "VLAN removal requires zero inline operand")
			}
			entry.flow.vlanPop = &vlanPopEdit{tags: ctx[35] / 2, reparse: ctx[16] == 2}
			continue
		}
		if i == 2 && ctx[19] == 0x0c {
			value := binary.BigEndian.Uint32(w[84:88])
			if value > 0xffffff || (rtc.context[25] != 0 && rtc.context[25] != 0xa) {
				return nil, gtaValidationError(sq.owner, w, "flow tag value or direction unsupported")
			}
			entry.flow.tag = &value
			continue
		}
		if i == 3 && ctx[19] == 0x12 {
			base := binary.BigEndian.Uint32(ctx[32:36])
			offset := binary.BigEndian.Uint32(w[88:92])
			control := binary.BigEndian.Uint32(w[92:96])
			// The supported a3 profile is color-blind: its GREEN start color
			// overrides the rule input before token policing. Vendor core-meter
			// entries use RED input; YELLOW/UNDEFINED remain unsupported.
			object := m.meters[base]
			if ctx[36] != 0x52 || rtc.context[25] != 0xa && rtc.context[25] != 0xb && rtc.context[25] != 0xc || object == nil || object.owner != rtc.owner || object.pd != binary.BigEndian.Uint32(rtc.context[16:20])&0xffffff || offset > 0xffffff || uint64(base-object.base)+uint64(offset) >= uint64(object.count) || control>>1 != 0 && control>>1 != 2 {
				return nil, gtaValidationError(sq.owner, w, "meter descriptor, owner, PD, offset, or color invalid")
			}
			selected := m.meters[base+offset]
			if selected == nil || selected.owner != rtc.owner || selected.pd != object.pd || selected.base != object.base {
				return nil, gtaValidationError(sq.owner, w, "selected meter owner, PD, or allocation mismatch")
			}
			// Primary DPDK HWS color matchers consume low0xff and share
			// upper24 with meter IDs (flow_dv_translate_item_meter_color).
			// This is the proven consumer contract, not a raw PRM write-mask quote.
			entry.flow.meter = &meterAction{id: base + offset, index: byte(control & 1), register: 5, colorMask: 0xff}
			continue
		}
		if i == 3 && ctx[19] == 0x0b && ctx[32] == 0x44 {
			header := binary.BigEndian.Uint32(w[92:96])
			if !ethernet.ValidVLANHeader(header) {
				return nil, gtaValidationError(sq.owner, w, "invalid inline VLAN header")
			}
			entry.flow.vlanPushHWS = &vlanPushEdit{header: header, reparse: ctx[16] == 2}
			continue
		}
		if i == 3 && ctx[19] == 0x0b {
			aid := binary.BigEndian.Uint32(ctx[36:40])
			offset := binary.BigEndian.Uint32(w[92:96])
			pd := binary.BigEndian.Uint32(rtc.context[16:20]) & 0xffffff
			if !m.validHeaderInsertBinding(rtc.owner, aid, offset, uint32(ctx[35])*2, &pd) {
				return nil, gtaValidationError(sq.owner, w, "header insertion argument binding invalid")
			}
			arg := m.argLeaf(aid)
			entry.flow.headerInsert = &headerInsertEdit{argument: arg, offset: (aid%arg.count + offset) * 64, size: uint32(ctx[35]) * 2}
			entry.flow.reparse = entry.flow.reparse || ctx[16] == 2
			continue
		}
		if i == 3 && ctx[19] == 0x0e {
			pid, aid := binary.BigEndian.Uint32(ctx[32:36]), binary.BigEndian.Uint32(ctx[36:40])
			argOffset := binary.BigEndian.Uint32(w[92:96])
			pd := binary.BigEndian.Uint32(rtc.context[16:20]) & 0xffffff
			if !m.validPatternBinding(rtc.owner, pid, aid, argOffset, &pd) {
				return nil, gtaValidationError(sq.owner, w, "modify-header pattern binding invalid")
			}
			arg := m.argLeaf(aid)
			entry.flow.pattern = &patternEdit{pattern: m.hwsLeaves[resourceKey{hwsPattern, pid}], argument: arg, offset: (aid%arg.count + argOffset) * 64}
			entry.flow.reparse = entry.flow.reparse || ctx[16] == 2
			continue
		}
		if i == 3 && (ctx[19] == 6 || ctx[19] == 5) {
			value := binary.BigEndian.Uint32(w[92:96])
			if op, ok := hws.InlinePacketSet(ctx[32:48]); ctx[19] == 6 && ok {
				args := make([]byte, 8)
				binary.BigEndian.PutUint32(args[4:], value)
				entry.flow.pattern = &patternEdit{pattern: &hwsLeaf{pattern: [][8]byte{op}}, argument: &hwsLeaf{argData: args}}
				entry.flow.reparse = entry.flow.reparse || ctx[16] == 2
			} else if ctx[19] == 6 && binary.BigEndian.Uint16(ctx[32:34]) == 0x1003 {
				if value > 0xffff {
					return nil, gtaValidationError(sq.owner, w, "EtherType exceeds 16 bits")
				}
				entry.flow.etherType = &etherTypeEdit{value: uint16(value), reparse: ctx[16] == 2}
			} else {
				action := append([]byte(nil), ctx[32:40]...)
				if ctx[19] == 6 {
					// Inline SET takes its value from STE DW7, including zero.
					// Public action.c setter_modify_header supplies even shared
					// constants there. Vendor inline SET (type 33) uses the runtime
					// setter; its mirror template 10560000ffffffff supplies
					// indices 0..15.
					// This supersedes the earlier descriptor-constant inference;
					// the stored STC stays unchanged. DW6 remains reserved below.
					binary.BigEndian.PutUint32(action[4:], value)
				} else if value != 0 {
					return nil, gtaValidationError(sq.owner, w, "COPY action requires zero inline value")
				}
				decoded, ok := parseHWSMetadataAction(action)
				if !ok || decoded.fromHashResult && (!direct || rtc.context[21] == 0) {
					return nil, gtaValidationError(sq.owner, w, "metadata action unsupported for this lookup mode")
				}
				entry.flow.metadata = &decoded
				entry.flow.reparse = entry.flow.reparse || ctx[16] == 2
			}
			continue
		}
		if i != 1 {
			if ctx[19] != 0 {
				return nil, gtaValidationError(sq.owner, w, "non-NOP action in unsupported position")
			}
			continue
		}
		switch ctx[19] {
		case 0x80:
			target := binary.BigEndian.Uint32(ctx[32:36])
			if err := m.validateActionSTEJump(rtc.owner, rtc.context[25], 3, ctx[32:48]); err != nil {
				return nil, fmt.Errorf("GTA jump: %w", err)
			}
			encoded := binary.BigEndian.Uint32(w[80:84])
			pool := m.hwsLeaves[resourceKey{hwsSTE, target}]
			if encoded&63 != 0 || encoded>>6 >= pool.count {
				return nil, gtaValidationError(sq.owner, w, "action STE index must be 64-byte aligned and within allocation")
			}
			entry.flow.actionSTE = &actionSTEJump{base: target, index: encoded >> 6, pool: pool, pd: binary.BigEndian.Uint32(rtc.context[16:20]) & 0xffffff}
			entry.flow.action = 4
		case 0x82, 0x87:
			target := binary.BigEndian.Uint32(ctx[32:36])
			table := m.tables[target]
			if table == nil || (table.owner != rtc.owner && !m.sharedAnchorTarget(rtc.owner, table) && !(ctx[19] == 0x82 && m.kernelHWSFDBTarget(rtc.owner, table))) || table.kind != hwsFlowTableKind(rtc.context[25]) || table.vport != 0 {
				return nil, gtaValidationError(sq.owner, w, "destination table missing or owner/kind/vport mismatch")
			}
			if ctx[19] == 0x87 {
				if (rtc.context[25] != 0xa && rtc.context[25] != 0xb && rtc.context[25] != 0xc) || table.owner != rtc.owner || table.kind != 4 || !table.rtc {
					return nil, gtaValidationError(sq.owner, w, "FDB_RX destination requires an owned FDB RTC table")
				}
				entry.flow.fdbRX = true
			}
			entry.flow.action, entry.flow.kind, entry.flow.destination = 4, 1, target
		case 0x81:
			target := binary.BigEndian.Uint32(ctx[32:36])
			tir := m.objects[resourceKey{0x900, target}]
			if (rtc.context[25] != 0 && rtc.context[25] != 0xa) || tir == nil || tir.owner != rtc.owner {
				return nil, gtaValidationError(sq.owner, w, "TIR missing or owner/direction mismatch")
			}
			if !m.tirReceiveOwned(tir, rtc.owner, binary.BigEndian.Uint32(rtc.context[16:20])&0xffffff, true) {
				return nil, gtaValidationError(sq.owner, w, "TIR receive binding invalid")
			}
			entry.flow.action, entry.flow.kind, entry.flow.destination = 4, 2, target
		case 0x84:
			switch rtc.context[25] {
			case 1:
				entry.flow.action = 1 // Native NIC_TX ALLOW continues to wire.
			case 0:
				entry.flow.action = 2 // Native NIC_RX terminal drop.
			case 0xa, 0xb, 0xc:
				// Experimental nv_hws MISS compatibility; see hws_stc.go.
				entry.flow.action = 4
				entry.flow.destination = uint32(m.managerVport())
			default:
				return nil, gtaValidationError(sq.owner, w, "unsupported MISS direction")
			}
		case 0x83:
			entry.flow.action = 2
		case 0x85, 0x86:
			var setup flowEntry
			if !m.validSTCDestination(ctx[19], ctx[32:48]) && !m.bindKernelSTCSetup(&setup, ctx, rtc.owner) {
				return nil, gtaValidationError(sq.owner, w, "destination descriptor invalid")
			}
			entry.flow.action = 4
			entry.flow.destination = uint32(binary.BigEndian.Uint16(ctx[34:36]))
			if ctx[19] == 0x86 {
				entry.flow.destination = 0xffff
			}
			if m.multiportForward != nil && !m.bindSTCOwner(&entry.flow, ctx, rtc.owner) {
				return nil, gtaValidationError(sq.owner, w, "foreign destination lease is unavailable")
			}
			owner := binary.BigEndian.Uint16(ctx[32:34])
			if m.multiportForward == nil && ctx[36]&0x80 != 0 && owner != uint16(get(m.caps[:], "cmd_hca_cap", "vhca_id")) {
				entry.flow.destinationOwner = owner
				entry.flow.destinationEpoch = m.remoteDestinationEpoch(entry.flow.destination, entry.flow.destinationOwner)
			}
		default:
			return nil, gtaValidationError(sq.owner, w, "unsupported terminal action")
		}
	}
	if entry.flow.actionSTE == nil && !allZero(w[80:84]) {
		return nil, gtaValidationError(sq.owner, w, "HIT offset supplied without action STE jump")
	}
	if entry.flow.counter != 0 {
		entry.flow.action |= 8 // HIT decoding above must not erase COUNTER.
	} else if !allZero(w[64:68]) {
		return nil, gtaValidationError(sq.owner, w, "counter data supplied without counter action")
	}
	if !jumbo && entry.flow.tag == nil && entry.flow.vlanPop == nil && entry.flow.vxlanDecap == nil && !allZero(w[84:88]) {
		return nil, gtaValidationError(sq.owner, w, "tag data supplied without tag action")
	}
	edited := entry.flow.etherType != nil || entry.flow.metadata != nil || entry.flow.pattern != nil || entry.flow.headerInsert != nil || entry.flow.vlanPushHWS != nil || entry.flow.meter != nil
	if !jumbo && (entry.flow.meter == nil && !allZero(w[88:92]) || edited && combo != 3 || !edited && (combo != 4 || !allZero(w[92:96]))) {
		return nil, gtaValidationError(sq.owner, w, "inline action fields or combination mismatch")
	}
	if direct {
		entry.slot = start + index
	} else if old != nil {
		entry.slot = old.slot
	} else {
		start := binary.BigEndian.Uint32(rtc.context[40:44])
		end := start + (uint32(1) << (rtc.context[22] + rtc.context[23]))
		entry.slot = end
		for slot := start; slot < end; slot++ {
			if ste.slots[slot] == nil {
				entry.slot = slot
				break
			}
		}
		if entry.slot == end {
			return nil, gtaValidationError(sq.owner, w, "STE allocation has no free slot")
		}
	}
	if audit != nil {
		audit.parsed(m.parsedGTARule(entry, key))
	}
	return func() {
		m.untrackHWSRQT(old)
		m.untrackSTC(old)
		m.trackHWSRQT(entry)
		m.trackSTC(entry)
		if rtc.entries == nil {
			rtc.entries = make(map[[44]byte]*hwsEntry)
		}
		if ste.slots == nil {
			ste.slots = make(map[uint32]*hwsEntry)
		}
		if direct {
			if rtc.indexed == nil {
				rtc.indexed = make(map[uint32]*hwsEntry)
			}
			rtc.indexed[index] = entry
		} else {
			rtc.entries[key] = entry
		}
		ste.slots[entry.slot] = entry
	}, nil
}
func (m *Model) activeSTC(stc *hwsLeaf, offset uint32) bool {
	return m.activeSTCUsage != nil && m.activeSTCUsage.Active(stcTarget{stc, offset})
}
func (m *Model) rtcMatch(ft *flowTable, match [512]byte) (*flowEntry, uint32, error) {
	hit, miss, _, err := m.rtcMatchHash(ft, match)
	return hit, miss, err
}
func (m *Model) rtcMatchHash(ft *flowTable, match [512]byte) (*flowEntry, uint32, uint32, error) {
	return m.rtcMatchHashDirection(ft, match, false, false)
}
func (m *Model) rtcMatchHashDirection(ft *flowTable, match [512]byte, forceRX, forceTX bool) (*flowEntry, uint32, uint32, error) {
	slot := 1
	if ft.kind == 0 || ft.kind == 1 || !forceTX && (forceRX || get(match[64:], "fte_match_set_misc", "source_port") == 0xffff) {
		slot = 0
	}
	id := ft.rtcs[slot]
	if id == 0 {
		return nil, 0, 0, nil
	} // An unbound slot follows the FT miss.
	rtc := m.hwsLeaves[resourceKey{hwsRTC, id}]
	fail := func(condition string) error {
		return fmt.Errorf("lookup RTC=%d owner=%d: %w", id, ft.owner, selectorError(nil, condition))
	}
	if rtc == nil {
		return nil, 0, 0, fail("RTC missing or retired")
	}
	if rtc.context[16]&0xc0 == 0x40 && rtc.context[21] == 0 {
		return nil, 0, 0, fail("indexed action RTC cannot be used for hash lookup")
	}
	if m.hwsLeaves[resourceKey{hwsSTC, binary.BigEndian.Uint32(rtc.context[32:36])}] == nil || m.hwsLeaves[resourceKey{hwsSTE, binary.BigEndian.Uint32(rtc.context[36:40])}] == nil {
		return nil, 0, 0, fail("RTC steering allocation missing or retired")
	}
	did := binary.BigEndian.Uint32(rtc.context[28:32])
	def := m.rtcDefiner(rtc.owner, did)
	// Existing entries (including restored state) must take the configured
	// miss instead of resolving an ambiguous action on this manager.
	if m.multiportForward != nil && def != nil && did != 0 {
		if def.tagPlans[1] == nil {
			def.tagPlans[1] = compileTagPlan(def.context, 5)
		}
		if def.tagPlans[1].MatchesOuterBucket() {
			return nil, binary.BigEndian.Uint32(rtc.context[44:48]), 0, nil
		}
	}
	tag, err := m.selectTagFormat(def, match, rtc.context[24])
	if err != nil {
		return nil, 0, 0, fmt.Errorf("lookup RTC=%d definer=%d owner=%d: %w", id, did, rtc.owner, err)
	}
	hash := m.hashTag(tag, rtc.context[24])
	entry := rtc.entries[tag]
	if rtc.context[16]&0xc0 == 0x40 {
		entry = rtc.indexed[hash&((uint32(1)<<rtc.context[23])-1)]
	}
	if m.activeSteeringTrace != nil {
		detail := fmt.Sprintf("rtc=%d definer=%d tag=%x hash=%08x miss_table=%d", id, did, tag, hash, binary.BigEndian.Uint32(rtc.context[44:48]))
		if entry != nil {
			detail += fmt.Sprintf(" hit_slot=%d stc_base=%d offsets=%v", entry.slot, binary.BigEndian.Uint32(rtc.context[32:36]), entry.offsets)
		} else {
			detail += " miss"
		}
		m.activeSteeringTrace.add(PacketSteeringEvent{Stage: "rtc_lookup", Detail: detail, Match: fmt.Sprintf("%x", match), Definer: fmt.Sprintf("%x", def.context)})
	}
	if entry != nil {
		return &entry.flow, 0, hash, nil
	}
	return nil, binary.BigEndian.Uint32(rtc.context[44:48]), 0, nil
}

func selectorError(def *hwsLeaf, condition string, fields ...diagnostic.Field) error {
	all := []diagnostic.Field{{Label: "rejected condition", Value: condition}}
	if def != nil {
		all = append(all, diagnostic.Field{Label: "owner UID", Value: fmt.Sprint(def.owner)})
	}
	all = append(all, fields...)
	if def != nil {
		all = append(all, diagnostic.Field{Label: "definer descriptor", Value: fmt.Sprintf("%x", def.context[:])})
	}
	return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "mlx5 selector validation failed", Fields: all}
}

// Source identities match plane-local QUERY_HCA_CAP maximum values. The paired
// host slot exists before it boots; no unobserved current state is fabricated.
func (m *Model) sourceGVMI(port uint16) (uint16, bool) {
	if m.embedded && port > 0 && port <= m.hostVFMax {
		return 16 + 64*uint16(m.plane) + port, true
	}
	if sf := m.sfFor(port); sf != nil && sf.model != nil {
		return uint16(get(sf.model.caps[:], "cmd_hca_cap", "vhca_id")), true
	}
	if !m.embedded {
		return 0, false
	}
	switch port {
	case uplinkVport:
		return 0, true
	case managerVport:
		return uint16(get(m.caps[:], "cmd_hca_cap", "vhca_id")), true
	case hostVport:
		return 1 + 2*uint16(m.plane), true
	}
	return 0, false
}

func gtaValidationError(uid uint16, w []byte, condition string) error {
	return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "mlx5 GTA validation failed", Fields: []diagnostic.Field{
		{Label: "owner UID", Value: fmt.Sprint(uid)}, {Label: "rejected condition", Value: condition},
		{Label: "WQE length", Value: fmt.Sprint(len(w))}, {Label: "control and action descriptors", Value: fmt.Sprintf("%x", w[:min(len(w), 96)])},
	}}
}

// CRC32 uses an indirect architecture-specific implementation. Reuse model-owned
// scratch so its conservative escape analysis does not allocate a tag per lookup.
// Hashing is synchronous on the model event thread and never retains the bytes.
func (m *Model) hashTag(tag [44]byte, format byte) uint32 {
	m.hwsHashScratch = tag
	return hwsTagHashBytes(&m.hwsHashScratch, format)
}
