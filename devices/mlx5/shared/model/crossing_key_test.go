//go:build !connectx9

// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestCrossingIntrospectionKey(t *testing.T) {
	m, mem, uid, _, sq, destination, _, _ := counterASOFixture(t)
	m.embedded, m.eswitchManager = true, true
	backend := &testIntrospection{ready: true}
	m.ConfigureIntrospection(backend)
	caps := m.maximumCaps()
	if get(caps[:], "cmd_hca_cap", "crossing_vhca_mkey") != 1 {
		t.Fatal("missing crossing capability")
	}
	m.embedded = false
	caps = m.maximumCaps()
	if get(caps[:], "cmd_hca_cap", "crossing_vhca_mkey") != 0 {
		t.Fatal("host crossing capability")
	}
	m.embedded = true
	pd := get32(m.objects[resourceKey{0x904, sq}].context[48:], "wq", "pd")
	in := make([]byte, 272)
	binary.BigEndian.PutUint16(in[2:], uid)
	ctx := in[16:80]
	for name, value := range map[string]uint64{"access_mode_1_0": 2, "access_mode_4_2": 1, "lr": 1, "rr": 1, "qpn": 0xffffff, "pd": uint64(pd), "mkey_7_0": 0x41, "start_addr": 0, "len": 1 << 32, "crossing_target_vhca_id": 1, "translations_octword_size": uint64(m.introspectionKey())} {
		set(ctx, "mkc", name, value)
	}
	out := firmware(t, m, 0x200, in, 16)
	if out[0] != 0 {
		t.Fatalf("crossing key rejected: %d", out[0])
	}
	key := binary.BigEndian.Uint32(out[8:])<<8 | 0x41
	qp := &rdmaQP{dpaOwner: uid}
	qpSet(qp.context[:], 0x28, 24, uint64(pd))
	q := m.newHostCopyQueue(1, qp, dmaRing{})
	if err := q.RDMA(true, destination, 0x100000300, key, 23, 16); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(mem.data[0x60300:0x60310], []byte{23, 24, 25, 26, 27, 28, 29, 30, 31, 32, 33, 34, 35, 36, 37, 38}) {
		t.Fatal("wrong host data")
	}
	before := backend.reads
	for _, bad := range []struct {
		key     uint32
		address uint64
	}{{key ^ 1, 23}, {key, 1<<32 - 8}} {
		if err := q.RDMA(true, destination, 0x100000300, bad.key, bad.address, 16); err == nil {
			t.Fatal("invalid crossing read")
		}
	}
	if err := q.RDMA(false, destination, 0x100000300, key, 23, 16); err == nil {
		t.Fatal("host write")
	}
	if err := m.copyOwnedKeys(uid+1, pd, key, 23, destination, 0x100000300, 16); err == nil {
		t.Fatal("foreign owner")
	}
	if backend.reads != before {
		t.Fatal("invalid operation reached host")
	}
	backend.ready = false
	if err := q.RDMA(true, destination, 0x100000300, key, 23, 16); err == nil {
		t.Fatal("disconnected host read")
	}
	backend.ready = true
	for _, field := range []string{"crossing_target_vhca_id", "translations_octword_size", "a", "umr_en", "pd"} {
		bad := bytes.Clone(in)
		set(bad[16:80], "mkc", field, get(bad[16:80], "mkc", field)+1)
		if firmware(t, m, 0x200, bad, 16)[0] == 0 {
			t.Fatal("invalid crossing accepted", field)
		}
	}
	// DOCA 3.5 uses mkey_umem_valid with no UMEM, a whole-address-space
	// range, and broad alias permissions. The underlying target stays read-only.
	sdk := bytes.Clone(in)
	sdk[12] = 0x40
	for field, value := range map[string]uint64{"length64": 1, "len": 0, "lw": 1, "rw": 1} {
		set(sdk[16:80], "mkc", field, value)
	}
	sdkOut := firmware(t, m, 0x200, sdk, 16)
	if sdkOut[0] != 0 {
		t.Fatalf("DOCA crossing request rejected: %d", sdkOut[0])
	}
	sdkKey := binary.BigEndian.Uint32(sdkOut[8:])<<8 | 0x41
	if err := q.RDMA(true, destination, 0x100000300, sdkKey, 23, 16); err != nil {
		t.Fatal(err)
	}
	before = backend.reads
	if err := q.RDMA(false, destination, 0x100000300, sdkKey, 23, 16); err == nil {
		t.Fatal("alias permissions bypassed read-only target")
	}
	if backend.reads != before {
		t.Fatal("write request reached target")
	}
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
	if err := restored.copyOwnedKeys(uid, pd, key, 23, destination, 0x100000300, 16); err == nil {
		t.Fatal("restored key used missing peer")
	}
	restored.ConfigureIntrospection(backend)
	if err := restored.copyOwnedKeys(uid, pd, key, 23, destination, 0x100000300, 16); err != nil {
		t.Fatal(err)
	}
	m = restored
	destroy := make([]byte, 16)
	binary.BigEndian.PutUint16(destroy[2:], uid)
	binary.BigEndian.PutUint32(destroy[8:], key>>8)
	if firmware(t, m, 0x202, destroy, 16)[0] != 0 {
		t.Fatal("destroy")
	}
	if err := m.copyOwnedKeys(uid, pd, key, 23, destination, 0x100000300, 16); err == nil {
		t.Fatal("destroyed key")
	}
}
