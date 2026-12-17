// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/binary"
	"errors"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
	"testing"
)

func TestOwnedRemoteReadRequiresLocalReadAtRegistration(t *testing.T) {
	m, _, uid, _, _, key, _, mid := counterASOFixture(t)
	ctx := m.mkeys[key>>8]
	for _, indirect := range []bool{false, true} {
		in := registeredKeyInput(uid, get32(ctx, "mkc", "pd"), mid)
		if indirect {
			in = steeringRequest(uid, 272)
			clear(in[16:80])
			for name, value := range map[string]uint64{"free": 1, "umr_en": 1, "access_mode_1_0": 2, "qpn": 0xffffff, "pd": get(ctx, "mkc", "pd"), "translations_octword_size": 1} {
				set(in[16:80], "mkc", name, value)
			}
		}
		set(in[16:80], "mkc", "rr", 1)
		set(in[16:80], "mkc", "lr", 0)
		// Invalid permissions must be rejected before allocating any registration.
		before := len(m.registeredKeys)
		out := firmware(t, m, 0x200, in, 16)
		if out[0] != 3 || len(m.registeredKeys) != before {
			t.Fatal("remote-only owned registration accepted", indirect, out[0])
		}
		set(in[16:80], "mkc", "lr", 1)
		mustCommand(t, m, 0x200, in)
	}
}

func TestUserUMRRejectsNonMemoryDoorbell(t *testing.T) {
	m, _, uid, uar, sqn, key, _, mid := counterASOFixture(t)
	obj := m.objects[resourceKey{0x904, sqn}]
	in := steeringRequest(uid, 272)
	in[25], in[34], in[40], in[196], in[232], in[268] = 12, 3<<3, 2<<6, 3, 0x10, 0x80
	for off, value := range map[int]uint32{28: get32(m.mkeys[key>>8], "mkc", "pd"), 36: uar, 148: get32(obj.context, "sqc", "cqn"), 252: mid, 264: mid} {
		binary.BigEndian.PutUint32(in[off:], value)
	}
	binary.BigEndian.PutUint64(in[184:], 4096)
	before := len(m.objects)
	if out := firmware(t, m, 0x500, in, 16); out[0] != 2 || len(m.objects) != before {
		t.Fatalf("nonzero UMR doorbell mode: status %d", out[0])
	}
	in[40] = 0
	mustCommand(t, m, 0x500, in)
}

func indirectReviewFixture(t *testing.T) (*Model, *memory, uint16, uint32, uint32, []byte) {
	t.Helper()
	m, mem, uid, _, sqn, host, _, _ := counterASOFixture(t)
	pd := get32(m.mkeys[host>>8], "mkc", "pd")
	in := steeringRequest(uid, 272)
	for name, value := range map[string]uint64{"free": 1, "umr_en": 1, "access_mode_1_0": 2, "lr": 1, "lw": 1, "qpn": 0xffffff, "pd": uint64(pd), "translations_octword_size": 1} {
		set(in[16:80], "mkc", name, value)
	}
	key := mustCommand(t, m, 0x200, in) << 8
	w := make([]byte, 144)
	binary.BigEndian.PutUint32(w[12:], key)
	w[16] = 0x20
	binary.BigEndian.PutUint16(w[20:], 1)
	binary.BigEndian.PutUint64(w[24:], 1|1<<29)
	set(w[64:128], "mkc", "len", 4)
	binary.BigEndian.PutUint32(w[128:], 16)
	binary.BigEndian.PutUint32(w[132:], host)
	binary.BigEndian.PutUint64(w[136:], 0x100000300)
	return m, mem, uid, sqn, key, w
}

func TestIndirectUMRUnreadableTranslationsRejectWithoutMutation(t *testing.T) {
	m, mem, uid, _, key, w := indirectReviewFixture(t)
	pd := get32(m.mkeys[key>>8], "mkc", "pd")
	ctx := make([]byte, 240)
	set(ctx[48:], "wq", "pd", uint64(pd))
	mem.failRead = 0x60300
	before := bytes.Clone(m.mkeys[key>>8])
	ok, err := m.applyIndirectUMR(&nicObject{owner: uid, registrationOnly: true, context: ctx}, w)
	if ok || !errors.Is(err, dpa.ErrPermission) || !errors.Is(err, errMemory) {
		t.Fatal("translation failure escaped rejection boundary", ok, err)
	}
	if !bytes.Equal(before, m.mkeys[key>>8]) || !allZero(m.registeredKeys[key>>8].klm) {
		t.Fatal("failed UMR changed key")
	}
}

func TestIndirectUMRRejectsRemoteOnlyPermissionUpdate(t *testing.T) {
	m, _, uid, _, key, w := indirectReviewFixture(t)
	pd := get32(m.mkeys[key>>8], "mkc", "pd")
	ctx := make([]byte, 240)
	set(ctx[48:], "wq", "pd", uint64(pd))
	w = w[:128]
	w[16] = 0
	binary.BigEndian.PutUint16(w[20:], 0)
	binary.BigEndian.PutUint64(w[24:], 1<<17|1<<19)
	set(w[64:128], "mkc", "rr", 1)
	before := bytes.Clone(m.mkeys[key>>8])
	if ok, err := m.applyIndirectUMR(&nicObject{owner: uid, registrationOnly: true, context: ctx}, w); err != nil || ok {
		t.Fatal("remote-only UMR permissions accepted", ok, err)
	}
	if !bytes.Equal(before, m.mkeys[key>>8]) {
		t.Fatal("rejected permission update changed key")
	}
}

func TestIndirectUMRTranslationFailureCompletesBothQueuePaths(t *testing.T) {
	for _, registrationOnly := range []bool{false, true} {
		t.Run(map[bool]string{false: "copy-qp", true: "registration-qp"}[registrationOnly], func(t *testing.T) {
			m, mem, uid, sqn, key, w := indirectReviewFixture(t)
			obj := m.objects[resourceKey{0x904, sqn}]
			pd, cq := get32(obj.context[48:], "wq", "pd"), get32(obj.context, "sqc", "cqn")
			var mid, uar uint32
			mid = obj.umem
			uar = get32(obj.context[48:], "wq", "uar_page")
			// The fixture's queue UMEM also backs the host-copy SQ and doorbell.
			if mid == 0 {
				for id, umem := range m.userMemory {
					if umem.owner == uid && len(umem.Pages) > 0 && umem.Pages[0]&^3 == 0x60000 {
						mid = id
						break
					}
				}
			}
			var id uint32
			if registrationOnly {
				in := steeringRequest(uid, 272)
				in[25], in[34], in[196], in[232], in[268] = 12, 3<<3, 3, 0x10, 0x80
				for off, value := range map[int]uint32{28: pd, 36: uar, 148: cq, 252: mid, 264: mid} {
					binary.BigEndian.PutUint32(in[off:], value)
				}
				binary.BigEndian.PutUint64(in[184:], 4096)
				id = mustCommand(t, m, 0x500, in)
				for op := uint16(0x502); op <= 0x504; op++ {
					in := steeringRequest(uid, 272)
					binary.BigEndian.PutUint32(in[8:], id)
					binary.BigEndian.PutUint32(in[28:], pd)
					mustCommand(t, m, op, in)
				}
			} else {
				id = addHostCopyQP(t, m, uid, uar, pd, cq, mid, 0)
			}
			w[3] = 0x25
			w[11] = 8
			binary.BigEndian.PutUint32(w[4:], id<<8|9)
			copy(mem.data[0x60000:], w)
			binary.BigEndian.PutUint32(mem.data[0x64004:], 3)
			mem.failRead = 0x60300
			before := bytes.Clone(m.mkeys[key>>8])
			if registrationOnly {
				if ok, err := m.transmit(id, m.objects[resourceKey{0x500, id}]); err != nil || !ok {
					t.Fatal("bad translation stopped registration queue", ok, err)
				}
			} else if err := m.pumpRDMA(); err != nil {
				t.Fatal("bad translation stopped copy pump", err)
			}
			if m.cqs[cq].producer != 1 || mem.data[0x4003f]&0xf0 != 0xd0 {
				t.Fatal("missing translation error CQE")
			}
			if !bytes.Equal(before, m.mkeys[key>>8]) || !allZero(m.registeredKeys[key>>8].klm) {
				t.Fatal("failed UMR mutated key")
			}
		})
	}
}
