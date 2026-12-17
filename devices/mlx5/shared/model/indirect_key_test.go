// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestOwnedIndirectKeyUMRCopyAndCheckpoint(t *testing.T) {
	m, mem, uid, uar, sqn, hostKey, _, mid := counterASOFixture(t)
	pd := get32(m.mkeys[hostKey>>8], "mkc", "pd")
	cq := get32(m.objects[resourceKey{0x904, sqn}].context, "sqc", "cqn")
	create := steeringRequest(uid, 272)
	for name, value := range map[string]uint64{"free": 1, "umr_en": 1, "access_mode_1_0": 2, "lr": 1, "lw": 1, "qpn": 0xffffff, "mkey_7_0": 0x42, "pd": uint64(pd), "translations_octword_size": 512} {
		set(create[16:80], "mkc", name, value)
	}
	id := mustCommand(t, m, 0x200, create)
	key := id<<8 | 0x42
	if err := m.copyOwnedKeys(uid, pd, hostKey, 0x100000300, key, 0, 8); err == nil {
		t.Fatal("free indirect key accepted")
	}
	qpIn := steeringRequest(uid, 272)
	qpIn[25] = 12
	qpIn[34] = 3 << 3
	qpIn[196] = 3
	qpIn[232] = 0x10
	qpIn[268] = 0x80
	for off, value := range map[int]uint32{28: pd, 36: uar, 148: cq, 252: mid, 264: mid} {
		binary.BigEndian.PutUint32(qpIn[off:], value)
	}
	binary.BigEndian.PutUint64(qpIn[184:], 4096)
	qpID := mustCommand(t, m, 0x500, qpIn)
	sq := m.objects[resourceKey{0x500, qpID}]
	if sq == nil || sq.owner != uid {
		t.Fatal("missing owned UMR queue")
	}
	for op := uint16(0x502); op <= 0x504; op++ {
		in := steeringRequest(uid, 272)
		binary.BigEndian.PutUint32(in[8:], qpID)
		binary.BigEndian.PutUint32(in[28:], pd)
		mustCommand(t, m, op, in)
	}
	w := make([]byte, 160)
	w[3] = 0x25
	binary.BigEndian.PutUint32(w[4:], qpID<<8|10)
	w[11] = 8
	binary.BigEndian.PutUint32(w[12:], key)
	w[16] = 0xa0
	binary.BigEndian.PutUint16(w[20:], 2)
	binary.BigEndian.PutUint64(w[24:], 1<<29|1<<6|1)
	set(w[64:128], "mkc", "len", 8)
	for i, addr := range []uint64{0x100000308, 0x100000310} {
		binary.BigEndian.PutUint32(w[128+i*16:], 4)
		binary.BigEndian.PutUint32(w[132+i*16:], hostKey)
		binary.BigEndian.PutUint64(w[136+i*16:], addr)
	}
	copy(mem.data[0x60000:], w)
	binary.BigEndian.PutUint32(mem.data[0x64004:], 3)
	if ok, err := m.transmit(qpID, sq); err != nil || !ok {
		t.Fatalf("UMR queue execution: %v %v", ok, err)
	}
	if get(m.mkeys[id], "mkc", "free") != 0 {
		t.Fatal("key not activated")
	}
	copy(mem.data[0x60300:], "ABCDEFGH")
	if err := m.copyOwnedKeys(uid, pd, hostKey, 0x100000300, key, 0, 8); err != nil {
		t.Fatal(err)
	}
	if string(mem.data[0x60308:0x6030c])+string(mem.data[0x60310:0x60314]) != "ABCDEFGH" {
		t.Fatal("indirect write incorrect")
	}
	if err := m.copyOwnedKeys(uid, pd, key, 0, hostKey, 0x100000320, 8); err != nil {
		t.Fatal(err)
	}
	if string(mem.data[0x60320:0x60328]) != "ABCDEFGH" {
		t.Fatal("indirect read incorrect")
	}
	// An invalid later child must reject the whole transfer before any write.
	before := bytes.Clone(mem.data)
	binary.BigEndian.PutUint32(m.registeredKeys[id].klm[20:], hostKey^1)
	if err := m.copyOwnedKeys(uid, pd, hostKey, 0x100000300, key, 0, 8); err == nil {
		t.Fatal("invalid child accepted")
	}
	if !bytes.Equal(before, mem.data) {
		t.Fatal("partial write on validation failure")
	}
	binary.BigEndian.PutUint32(m.registeredKeys[id].klm[20:], hostKey)

	// Updates and transfers must retain ownership and reject cycles.
	oldContext, oldList := bytes.Clone(m.mkeys[id]), bytes.Clone(m.registeredKeys[id].klm)
	bad := bytes.Clone(w)
	bad[16] = 0xc0
	binary.BigEndian.PutUint16(bad[20:], 513)
	if ok, err := m.applyUMR(sq, bad); err != nil || ok {
		t.Fatal("oversized UMR accepted", ok, err)
	}
	if !bytes.Equal(oldContext, m.mkeys[id]) || !bytes.Equal(oldList, m.registeredKeys[id].klm) {
		t.Fatal("failed UMR mutated key")
	}
	sq.owner = uid + 1
	if ok, err := m.applyUMR(sq, w); err != nil || ok {
		t.Fatal("foreign UMR accepted", ok, err)
	}
	sq.owner = uid
	m.registeredKeys[hostKey>>8].owner = uid + 1
	if err := m.copyOwnedKeys(uid, pd, key, 0, hostKey, 0x100000320, 8); err == nil {
		t.Fatal("foreign child accepted")
	}
	m.registeredKeys[hostKey>>8].owner = uid
	binary.BigEndian.PutUint32(m.registeredKeys[id].klm[4:], key)
	binary.BigEndian.PutUint64(m.registeredKeys[id].klm[8:], 0)
	if _, err := m.ownedKeyPlan(uid, pd, key, 0, 4, false, 0); err == nil {
		t.Fatal("cyclic indirect key accepted")
	}
	copy(m.registeredKeys[id].klm, oldList)
	if err := m.Freeze(t.Context()); err != nil {
		t.Fatal(err)
	}
	state, err := m.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	restored := checkpointTarget(t, m, mem)
	if err := restored.Deserialize(state); err != nil {
		t.Fatal(err)
	}
	if err := restored.Resume(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := restored.copyOwnedKeys(uid, pd, key, 0, hostKey, 0x100000330, 8); err != nil {
		t.Fatal(err)
	}
	if string(mem.data[0x60330:0x60338]) != "ABCDEFGH" {
		t.Fatal("snapshot lost indirect translations")
	}
	req := steeringRequest(uid, 16)
	binary.BigEndian.PutUint32(req[8:], id)
	mustCommand(t, restored, 0x202, req)
	if err := restored.copyOwnedKeys(uid, pd, key, 0, hostKey, 0x100000330, 8); err == nil {
		t.Fatal("destroyed key accepted")
	}
}

func TestIndirectKeyEmptyInlineInitialization(t *testing.T) {
	m, _, uid, _, _, host, _, _ := counterASOFixture(t)
	pd := get32(m.mkeys[host>>8], "mkc", "pd")
	in := steeringRequest(uid, 272+512*16)
	for name, value := range map[string]uint64{"umr_en": 1, "access_mode_1_0": 2, "lr": 1, "lw": 1, "qpn": 0xffffff, "pd": uint64(pd), "translations_octword_size": 512} {
		set(in[16:80], "mkc", name, value)
	}
	binary.BigEndian.PutUint32(in[96:], 512)
	id := mustCommand(t, m, 0x200, in)
	if _, err := m.ownedKeyPlan(uid, pd, id<<8, 0, 1, false, 0); err == nil {
		t.Fatal("empty inline key authorized bytes")
	}
	if err := m.validateCheckpointIndirectKeys(); err != nil {
		t.Fatal(err)
	}
	in[272] = 1
	if out := firmware(t, m, 0x200, in, 16); out[0] != 3 {
		t.Fatal("nonempty initialization accepted without validation")
	}
}
