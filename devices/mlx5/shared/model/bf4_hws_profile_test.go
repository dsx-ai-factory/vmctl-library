//go:build !connectx9

// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestBF4HWSCapabilitiesAndTopology(t *testing.T) {
	for _, plane := range []uint8{0, 1} {
		for _, manager := range []bool{false, true} {
			m, _ := newTestModel(t)
			if err := m.ConfigurePlane(plane); err != nil {
				t.Fatal(err)
			}
			m.ConfigureFunction(manager, true, 9, nil)
			m.ConfigureESwitchManager(manager)
			m.enabled, m.initialized = true, true
			uid := steeringUID(t, m)
			for _, group := range []uint16{0, 12, 0x1b, 0x20} {
				var previous []byte
				for _, owner := range []uint16{0, uid} {
					for _, mode := range []uint16{0, 1} {
						in := steeringRequest(owner, 16)
						binary.BigEndian.PutUint16(in[6:], group<<1|mode)
						out := ownerStatus(t, m, 0x100, in, 4112, 0)
						// KLM registration support is intentionally scoped to user contexts;
						// the HWS capability payload must otherwise remain owner-invariant.
						if group == 0 {
							set(out[16:], "cmd_hca_cap", "log_max_klm_list_size", 0)
							set(out[16:], "cmd_hca_cap", "umr_indirect_mkey_disabled", 1)
						}
						if previous != nil && !bytes.Equal(previous, out) {
							t.Fatal("capabilities changed by UID or current/max query")
						}
						previous = out
					}
				}
				switch group {
				case 0:
					caps := previous[16:]
					if get(caps, "cmd_hca_cap", "wqe_based_flow_table_update_cap") != 1 || get(caps, "cmd_hca_cap", "match_definer_format_supported") != uint64(1)<<61 {
						t.Fatal("missing bounded HWS discovery")
					}
					for _, field := range []string{"sf", "cross_vhca_rqt"} {
						// Named fields are part of the wire map; unsupported facilities stay zero.
						if get(caps, "cmd_hca_cap", field) != 0 {
							t.Fatalf("advertised unsupported %s", field)
						}
					}
					if (get(caps, "cmd_hca_cap", "hairpin") != 0) != manager {
						t.Fatal("hairpin gate escaped manager")
					}
					if 1<<get(caps, "cmd_hca_cap", "log_max_num_header_modify_argument") != hwsARGSlots {
						t.Fatal("ARG capacity mismatch")
					}
				case 0x1b:
					caps := previous[16:]
					if 1<<get(caps, "wqe_based_flow_table_cap", "log_max_num_ste") != hwsSTELimit || 1<<get(caps, "wqe_based_flow_table_cap", "log_max_num_stc") != hwsSTCLimit {
						t.Fatal("resource capacity mismatch")
					}
					if get(caps, "wqe_based_flow_table_cap", "rtc_linear_lookup_table") != 0 {
						t.Fatal("linear lookup advertised")
					}
					if (get(caps, "wqe_based_flow_table_cap", "fdb_unified_en") != 0) != manager {
						t.Fatal("FDB capability escaped manager")
					}
				}
			}
			for _, direction := range []byte{0, 1, 0xa, 0xb, 0xc} {
				in := hwsRequest(uid, hwsSTE, 0, 144)
				in[33] = direction
				want := byte(0)
				if direction > 1 && !manager {
					want = 3
				}
				ownerStatus(t, m, 0xa00, in, 16, want)
			}
			if manager {
				for port, want := range map[uint16]uint16{hostVport: 1 + 2*uint16(plane), managerVport: 2 + 2*uint16(plane), uplinkVport: 0} {
					got, ok := m.sourceGVMI(port)
					if !ok || got != want {
						t.Fatalf("plane %d vport %x: %d/%v, want %d", plane, port, got, ok, want)
					}
				}
				if _, ok := m.sourceGVMI(0x803e); ok {
					t.Fatal("unallocated SF acquired identity")
				}
			} else if _, ok := m.sourceGVMI(managerVport); ok {
				t.Fatal("host acquired manager topology")
			}
		}
	}
}

func TestBF4HWSFDBDirectTIRPreservesEditsAndTag(t *testing.T) {
	m, mem, _, sq, old, _, tir, _ := nicHWSFixture(t)
	pd := binary.BigEndian.Uint32(m.hwsLeaves[resourceKey{hwsRTC, old}].context[16:20]) & 0xffffff
	in := rtcRequest(t, m, 0, 0xa)
	binary.BigEndian.PutUint32(in[32:], pd)
	si := hwsRequest(0, hwsSTC, 0, 144)
	si[12], si[33] = 3, 0xa
	sid := mustCommand(t, m, 0xa00, si)
	binary.BigEndian.PutUint32(in[48:], sid)
	for i, pos := range []byte{0, 3, 5, 6, 7} {
		action, target := byte(0), uint32(0)
		if i == 1 {
			action, target = 0x81, tir
		}
		if i == 2 {
			action = 0x0c
		}
		mustCommand(t, m, 0xa01, stcModify(0, sid, uint32(i), action, pos, target))
	}
	mustCommand(t, m, 0xa01, etherTypeSTC(0, sid, 3, 2))
	rtc := mustCommand(t, m, 0xa00, in)
	table := graphTable(t, m, 0, 0, true)
	mustCommand(t, m, 0x93c, rtcBind(0, table, rtc, 0))
	gtaRoot(t, m, table)
	frame := ethernetFrame()
	w := gtaWQE(sq, rtc, 0, false, frame)
	clear(w[112:]) // Trivial zero-mask definer.
	binary.BigEndian.PutUint32(w[20:], 3<<29)
	clear(w[36:40])
	binary.BigEndian.PutUint32(w[84:], 0x123456)
	binary.BigEndian.PutUint32(w[92:], 0x88b5)
	postGTA(t, m, mem, sq, w)
	if mem.data[0x4003f] != 0 {
		t.Fatalf("GTA cqe=%x", mem.data[0x40000:0x40040])
	}
	match, _, _ := m.ingressMatch(uplinkVport, 0, frame)
	view := flowPacket{frame: frame}
	hit, _, end, err := m.walkPacketFlowResult(table, match, nil, &view)
	if err != nil || end != flowHit || hit.kind != 2 {
		t.Fatalf("FDB walk hit=%+v end=%v err=%v", hit, end, err)
	}
	// An empty NIC root ensures this packet uses the FDB's explicit TIR.
	m.rootTable = 0
	m.SetManagedLinks(&testLink{}, &testLink{})
	m.port.admin, m.port.uplinkAdmin = 1, 2
	m.forwardManaged(uplinkVport, 0, frame)
	want := bytes.Clone(frame)
	binary.BigEndian.PutUint16(want[12:], 0x88b5)
	if !bytes.Equal(mem.data[0x61000:0x61000+len(want)], want) || mem.data[0x4103f] != 0x20 || binary.BigEndian.Uint32(mem.data[0x41038:])&0xffffff != 0x123456 {
		t.Fatalf("FDB TIR lost edit/tag: cqe=%x", mem.data[0x41000:0x41040])
	}
	if !bytes.Equal(frame, ethernetFrame()) {
		t.Fatal("borrowed frame modified")
	}
}

func TestBF4HWSModelsDoNotShareRulesOrAllocations(t *testing.T) {
	a, amem, alink, asq, artc, atable := gtaFixture(t)
	b, bmem, blink, bsq, brtc, btable := gtaFixture(t)
	if artc != brtc || asq != bsq || atable != btable {
		t.Fatal("fixture must reuse function-local numeric IDs")
	}
	gtaRoot(t, a, atable)
	gtaRoot(t, b, btable)
	frame := ethernetFrame()
	postGTA(t, a, amem, asq, gtaWQE(asq, artc, 0, false, frame))
	a.forwardManaged(hostVport, 0, frame)
	b.forwardManaged(hostVport, 0, frame)
	if len(alink.tx) != 1 || len(blink.tx) != 0 {
		t.Fatal("rule escaped its BF4 model")
	}
	postGTA(t, b, bmem, bsq, gtaWQE(bsq, brtc, 0, false, frame))
	a.Reset()
	b.forwardManaged(hostVport, 0, frame)
	if len(blink.tx) != 1 {
		t.Fatal("reset of one BF4 affected another")
	}
}

func TestBF4HWSQueryAndSharedIdentityAuthority(t *testing.T) {
	m, _ := bf4HWSManager(t)
	uid := steeringUID(t, m)
	for _, group := range []uint16{12, 0x1b, 0x20} {
		for _, owner := range []uint16{0, uid} {
			in := steeringRequest(owner, 16)
			binary.BigEndian.PutUint16(in[6:], group<<1|1)
			for _, at := range []int{4, 5, 8, 9, 10, 11, 12, 13, 14, 15} {
				bad := bytes.Clone(in)
				bad[at] = 1
				ownerStatus(t, m, 0x100, bad, 4112, 3)
			}
			ownerStatus(t, m, 0x100, append(in, 0), 4112, 3)
			ownerStatus(t, m, 0x100, in, 4111, 0x51)
		}
	}
	// Kernel shared-anchor identity can allocate firmware tables, never HWS
	// resources or global roots, and cannot be claimed by a DevX context.
	create := steeringRequest(sharedSteeringUID, 64)
	create[16] = 4
	table := mustCommand(t, m, 0x930, create)
	root := steeringRequest(sharedSteeringUID, 64)
	root[16] = 4
	binary.BigEndian.PutUint32(root[20:], table)
	ownerStatus(t, m, 0x92f, root, 16, 3)
	leaf := hwsRequest(sharedSteeringUID, hwsDefiner, 0, 144)
	leaf[35] = 61
	ownerStatus(t, m, 0xa00, leaf, 16, 3)
	foreign := steeringRequest(uid, 64)
	foreign[16] = 4
	binary.BigEndian.PutUint32(foreign[20:], table)
	ownerStatus(t, m, 0x931, foreign, 16, 3)
	plain, _ := newTestModel(t)
	plain.enabled, plain.initialized = true, true
	ownerStatus(t, plain, 0x930, create, 16, 3)
}

func TestBF4HWSProviderTerminalFDBMissTable(t *testing.T) {
	m, _ := bf4HWSManager(t)
	uid := steeringUID(t, m)
	// Captured stock nv_hws CREATE_FLOW_TABLE at the advertised FDB max level.
	in := steeringRequest(uid, 64)
	in[16], in[25] = 4, 255
	id := mustCommand(t, m, 0x930, in)
	if m.tables[id].rtc || m.tables[id].owner != uid {
		t.Fatal("terminal firmware table acquired RTC or foreign authority")
	}
	in[16] = 0
	ownerStatus(t, m, 0x930, in, 16, 3) // NIC levels retain their independent bound.
}

func TestBF4HWSManagerTIRCapacityMatchesDiscovery(t *testing.T) {
	m, _ := bf4HWSManager(t)
	uid := steeringUID(t, m)
	_, rq := makeHairpinPair(t, m, uid, 16, 10)
	in := steeringRequest(uid, 272)
	set(in[32:], "tirc", "inline_rqn", uint64(rq))
	caps := firmware(t, m, 0x100, make([]byte, 16), 4112)
	limit := uint32(1) << get(caps[16:], "cmd_hca_cap", "log_max_tir")
	if limit != m.objectLimit(0x900) || limit != 256 {
		t.Fatal("TIR allocation/discovery mismatch")
	}
	for i := uint32(0); i < limit; i++ {
		mustCommand(t, m, 0x900, in)
	}
	ownerStatus(t, m, 0x900, in, 16, 0xf)
	plain, _ := newTestModel(t)
	if plain.objectLimit(0x900) != 64 {
		t.Fatal("manager TIR budget escaped host profile")
	}
}

func TestBF4HWSFlowTableBudgetsArePerNamespace(t *testing.T) {
	m, _ := bf4HWSManager(t)
	uid := steeringUID(t, m)
	for _, kind := range []byte{0, 1, 4} {
		in := steeringRequest(uid, 64)
		in[16] = kind
		limit := uint32(1) << m.flowTableCountLog(kind)
		if limit != 512 {
			t.Fatal("unexpected HWS namespace budget")
		}
		for i := uint32(0); i < limit; i++ {
			mustCommand(t, m, 0x930, in)
		}
		ownerStatus(t, m, 0x930, in, 16, 0xf)
	}
	if m.flowTableCountLog(3) != 6 {
		t.Fatal("HWS pool changed ingress ACL quota")
	}
}
