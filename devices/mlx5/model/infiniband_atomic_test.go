// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/nvidia-dev/vmctl/devices/mlx5/ib/transport"
)

func TestInfiniBandAtomicCapabilitiesAndConfiguration(t *testing.T) {
	m, _ := ibFirmwareFixture(t, 0x6000)
	for _, modifier := range []uint16{6, 7} {
		in := make([]byte, 16)
		binary.BigEndian.PutUint16(in[6:], modifier)
		out := firmware(t, m, 0x100, in, 4112)
		if out[0] != 0 || out[24] != 0x42 || binary.BigEndian.Uint16(out[34:36]) != 3 || binary.BigEndian.Uint16(out[38:40]) != 8 {
			t.Fatalf("atomic capability group: %x", out[:48])
		}
	}
	m.initialized = false
	in := make([]byte, 4112)
	binary.BigEndian.PutUint16(in[6:], 6)
	in[24] = 0x40 // host endian results, stock driver SET_HCA_CAP
	if out := firmware(t, m, 0x109, in, 16); out[0] != 0 {
		t.Fatalf("set host endian: %x", out)
	}
	in[24] = 0
	if out := firmware(t, m, 0x109, in, 16); out[0] == 0 {
		t.Fatal("unsupported endian mode accepted")
	}
	if get(m.caps[:], "cmd_hca_cap", "atomic") != 1 || get(m.caps[:], "cmd_hca_cap", "log_max_qp_sz") != 12 || get(m.caps[:], "cmd_hca_cap", "log_max_ra_req_qp") != 4 || get(m.caps[:], "cmd_hca_cap", "log_max_ra_res_qp") != 4 {
		t.Fatal("capability limits disagree with implemented queues")
	}
}

func TestInfiniBandQPReadDepthAndAtomicPermissionQuery(t *testing.T) {
	m, _ := ibFirmwareFixture(t, 0x6100)
	qpn := ibCreateQP(t, m, 0, false)
	ibModify(t, m, qpn, 0x502, nil)
	in := make([]byte, 272)
	binary.BigEndian.PutUint32(in[8:], qpn)
	binary.BigEndian.PutUint32(in[16:], 0xe)
	c := in[24:256]
	c[61] = 1
	c[145] = 4<<5 | 1 // log_rra_max=4, atomic mode IB compatible
	c[146] = 0xe0     // read, write and atomic access
	mustCommand(t, m, 0x503, in)
	ibModify(t, m, qpn, 0x504, func(c []byte) { c[113] = 4 << 5 })
	q := m.ib.qps[qpn]
	if !q.config.RemoteAtomic || !q.config.RemoteRead || !q.config.RemoteWrite {
		t.Fatal("QP access permissions were lost")
	}
	out := firmware(t, m, 0x50b, ibQPQueryRequest(0, qpn, 16), 272)
	if out[0] != 0 || out[24+145] != 4<<5|1 || out[24+113]>>5 != 4 {
		t.Fatalf("QP read-depth query: %x", out[24:])
	}
	bad := bytes.Clone(in)
	bad[24+145] = 5<<5 | 1
	if out := firmware(t, m, 0x505, bad, 16); out[0] == 0 {
		t.Fatal("read depth beyond advertised capacity accepted")
	}
}

func TestInfiniBandGuestAtomicWQEAndCompletion(t *testing.T) {
	for _, op := range []byte{0x11, 0x12} {
		a, am, b, bm, aq, bq := ibPair(t, 0)
		set(b.mkeys[1], "mkc", "a", 1)
		in := make([]byte, 272)
		binary.BigEndian.PutUint32(in[8:], bq)
		binary.BigEndian.PutUint32(in[16:], 1<<2)
		in[24+145] = 1
		in[24+146] = 0x20
		mustCommand(t, b, 0x505, in)
		binary.LittleEndian.PutUint64(bm.data[0x70000:], 41)
		w := am.data[0x50080:0x500c0]
		w[3], w[11] = op, 8
		binary.BigEndian.PutUint32(w[4:], aq<<8|4)
		binary.BigEndian.PutUint64(w[16:], 0x70000)
		binary.BigEndian.PutUint32(w[24:], 0x144)
		binary.BigEndian.PutUint64(w[32:], 9)
		binary.BigEndian.PutUint64(w[40:], 41)
		ibSGE(w[48:], 0x60000, 8)
		binary.BigEndian.PutUint32(am.data[0x30014:], 1)
		a.ringSQ(2, aq)
		ibPump(t, a, b)
		want := uint64(9)
		if op == 0x12 {
			want = 50
		}
		if binary.LittleEndian.Uint64(bm.data[0x70000:]) != want || binary.LittleEndian.Uint64(am.data[0x60000:]) != 41 {
			t.Fatal("atomic data or native-endian result mismatch")
		}
		if a.cqs[1].producer != 1 || am.data[0x4003f] != 0 || am.data[0x40038] != op {
			t.Fatalf("atomic send CQE: %x", am.data[0x40000:0x40040])
		}
		if b.cqs[2].producer != 0 {
			t.Fatal("atomic operation consumed a receive WR")
		}
	}
}

func TestInfiniBandAtomicMemoryUsesDedicatedPermission(t *testing.T) {
	m, mem := ibFirmwareFixture(t, 0x6200)
	d := infiniBandMemory{m}
	ctx := m.mkeys[1]
	set(ctx, "mkc", "rr", 0)
	set(ctx, "mkc", "rw", 0)
	set(ctx, "mkc", "a", 1)
	binary.LittleEndian.PutUint64(mem.data[0x60000:], 7)
	if old, err := d.Atomic(1, 0x144, 0x60000, 0, 4, true); err != nil || old != 7 {
		t.Fatalf("atomic-only MR: %d %v", old, err)
	}
	if err := d.Validate(1, 0x144, 0x60000, 8, transport.RemoteRead); err == nil {
		t.Fatal("atomic permission granted ordinary remote read")
	}
	set(ctx, "mkc", "a", 0)
	if _, err := d.Atomic(1, 0x144, 0x60000, 0, 4, true); err == nil {
		t.Fatal("missing atomic permission accepted")
	}
	if got := binary.LittleEndian.Uint64(mem.data[0x60000:]); got != 11 {
		t.Fatalf("rejected atomic changed memory: %d", got)
	}
}

func TestInfiniBandResetRestoresGlobalSourceIdentity(t *testing.T) {
	m, _ := ibFirmwareFixture(t, 0x6300)
	current, err := m.ib.port.GID(0)
	if err != nil {
		t.Fatal(err)
	}
	stale := current
	stale[0] ^= 0x10
	m.ib.engine.SetGIDs([][16]byte{stale})
	m.resetInfiniBand()
	c := transport.QPConfig{QPN: 2, Type: transport.UD, PD: 1, PKey: 0xffff, MTU: 256}
	if err := m.ib.engine.CreateQP(c); err != nil {
		t.Fatal(err)
	}
	for _, state := range []transport.State{transport.Init, transport.RTR, transport.RTS} {
		c.State = state
		if err := m.ib.engine.ModifyQP(c); err != nil {
			t.Fatal(err)
		}
	}
	r := transport.SendRequest{Inline: []byte{1}, DestinationQPN: 2, DestinationLID: 1,
		Route: transport.GlobalRoute{Present: true, SourceGID: current, DestinationGID: current}}
	if err := m.ib.engine.PostSend(2, r); err != nil {
		t.Fatalf("reset retained old source identity: %v", err)
	}
	r.Route.SourceGID = stale
	if err := m.ib.engine.PostSend(2, r); err == nil {
		t.Fatal("reset retained retired source GID")
	}
}
