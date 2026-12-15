// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: MIT

package model

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"testing"

	"github.com/NVIDIA/vmctl/devices/mlx5/packet"
)

func TestPairedSwitchNegotiationAndWire(t *testing.T) {
	a, mem, p0, uid, uar, sq, rtc, target, root, group := userEntryFixture(t)
	b, _, p1, _, _, _, _, _, _, _ := userEntryFixture(t)
	left := &hostFunctionPeers{id: "a", role: "dpu", connected: true, capacity: 16}
	right := &hostFunctionPeers{id: "b", role: "dpu-b", connected: true, capacity: 16}
	left.remote, right.remote = right, left
	for i, m := range []*Model{a, b} {
		m.enabled = false
		m.embedded = true
		m.SetPairedUplinks(true)
		m.SetSwitchManager(0x0200000012345678)
		if err := m.ConfigureMultiport(packet.NewRouter([]*hostFunctionPeers{left, right}[i]).Multiport(), i == 1); err != nil {
			t.Fatal(err)
		}
		m.enabled, m.initialized = true, true
		if got := get(m.caps[:], "cmd_hca_cap", "vhca_id"); got != uint64(MaxVFs+2+i) {
			t.Fatal(got)
		}
	}
	poll := func() {
		t.Helper()
		for range 5 {
			for _, m := range []*Model{a, b} {
				if err := m.multi.poll(); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	poll()
	stc := binary.BigEndian.Uint32(a.hwsLeaves[resourceKey{hwsRTC, rtc}].context[32:36])
	cmd := stcModify(uid, stc, 1, 0x86, 3, 0)
	cmd[52] = 0x80
	binary.BigEndian.PutUint16(cmd[48:], MaxVFs+3)
	ownerStatus(t, a, 0xa01, cmd, 16, 3)
	transition := func(op uint16) {
		t.Helper()
		// Consume completions before reusing the command slot.
		for _, eq := range a.eqs {
			eq.consumer = eq.producer
		}
		d := request(mem, 0, op, 16)
		if op == 0x840 {
			d[24], d[26] = 0x80, 2
			signDescriptor(d)
		}
		writeBE(t, a, 0x18, 1)
		if d[63] != 1 {
			t.Fatalf("released before peer ACK %x", d)
		}
		writeBE(t, a, 0x18, 1)
		poll()
		if d[63] != 0 || d[32] != 0 || xor(d) != 0xff {
			t.Fatalf("failed transition %x", d)
		}
	}
	guid := func(m *Model) uint64 {
		in := make([]byte, 16)
		out := make([]byte, 272)
		binary.BigEndian.PutUint16(in, 0x754)
		if err := m.dispatch(in, out); err != nil || out[0] != 0 {
			t.Fatalf("guid: %v %d", err, out[0])
		}
		return get(out[16:], "nic_vport_context", "system_image_guid")
	}
	if guid(a) != guid(b) {
		t.Fatal("driver cannot discover sibling")
	}
	ctx, err := hex.DecodeString(pairedEthernetDefiner)
	if err != nil {
		t.Fatal(err)
	}
	definer := hwsRequest(uid, hwsDefiner, 0, 144)
	copy(definer[16:], ctx)
	ownerStatus(t, a, 0xa00, definer, 16, 3)
	transition(0x840)
	ownerStatus(t, a, 0xa00, definer, 16, 0)
	if guid(a) != guid(b) {
		t.Fatal("active PFs report different switch domains")
	}
	if !a.multi.active() || !b.multi.active() {
		t.Fatal("missing coordinated activation")
	}
	mustCommand(t, a, 0xa01, cmd)
	frame := ethernetFrame()
	userPostGTA(t, a, mem, uar, sq, gtaWQE(sq, rtc, 0, false, frame))
	mustCommand(t, a, 0x936, entryJump(0, root, group, target))
	forward := func() {
		t.Helper()
		if _, err := a.forwardSwitch(switchPacket{source: 0, frame: frame}); err != nil {
			t.Fatal(err)
		}
		poll()
	}
	forward()
	if len(p0.tx) != 0 || len(p1.tx) != 1 || !bytes.Equal(frame, p1.tx[0]) {
		t.Fatalf("p0=%d p1=%d", len(p0.tx), len(p1.tx))
	}
	// A secondary root must execute on the primary, even when both PFs
	// have allocated the same local table number.
	remoteRoot, remoteGroup := switchTestTable(t, a, 4)
	poll()
	switchTestRule(t, a, remoteRoot, remoteGroup, 1, 0xffff, 0, 0, 0xffff)
	bind := make([]byte, 64)
	bind[16], bind[28] = 4, 0x80
	binary.BigEndian.PutUint32(bind[20:], remoteRoot)
	binary.BigEndian.PutUint16(bind[30:], MaxVFs+2)
	mustCommand(t, b, 0x92f, bind)
	if _, err := b.forwardSwitch(switchPacket{source: 0xffff, frame: frame}); err != nil {
		t.Fatal(err)
	}
	poll()
	if len(p0.tx) != 1 || !bytes.Equal(frame, p0.tx[0]) || len(p1.tx) != 1 {
		t.Fatalf("remote root p0=%d p1=%d", len(p0.tx), len(p1.tx))
	}
	p0.tx = nil
	a.fdbRoot = root
	transition(0x844)
	if !a.multi.vport.Active() || !b.multi.vport.Active() {
		t.Fatal("missing NIC aggregation")
	}
	transition(0x845)
	transition(0x843)
	if a.multi.active() || b.multi.active() || guid(a) != guid(b) {
		t.Fatal("teardown must revoke forwarding and retain discovery identity")
	}
	transition(0x840)
	forward()
	if len(p0.tx) != 0 || len(p1.tx) != 1 {
		t.Fatal("stale rule survived reactivation")
	}
	b.Reset()
	poll()
	if a.multi.active() {
		t.Fatal("peer reset left forwarding active")
	}
}

func TestMultiportHostMaximumCap2(t *testing.T) {
	m, _ := newTestModel(t)
	m.ConfigureHostFunctions(nil, true, false, 0, [6]byte{})
	m.SetPairedUplinks(true)
	m.enabled = true
	in := make([]byte, 16)
	in[7], in[8] = 0x40, 0x80
	ownerStatus(t, m, 0x100, in, 4112, 0)
	in[7] = 0x41
	ownerStatus(t, m, 0x100, in, 4112, 3)
	in[7], in[11] = 0x40, 1
	ownerStatus(t, m, 0x100, in, 4112, 3)
}

func TestPairedHardwareVLANRemoval(t *testing.T) {
	m, mem, link, uid, uar, sq, rtc, target, root, group := userEntryFixture(t)
	m.SetPairedUplinks(true)
	stc := binary.BigEndian.Uint32(m.hwsLeaves[resourceKey{hwsRTC, rtc}].context[32:])
	mustCommand(t, m, 0xa01, stcModify(uid, stc, 2, 8, 5, 0x70020002))
	frame := ethernetFrame()
	tagged := append(bytes.Clone(frame[:12]), 0x81, 0, 0, 1)
	tagged = append(tagged, frame[12:]...)
	userPostGTA(t, m, mem, uar, sq, gtaWQE(sq, rtc, 0, false, tagged))
	mustCommand(t, m, 0x936, entryJump(0, root, group, target))
	if _, err := m.forwardSwitch(switchPacket{frame: tagged}); err != nil {
		t.Fatal(err)
	}
	if len(link.tx) != 1 || !bytes.Equal(link.tx[0], frame) {
		t.Fatal("wire frame retained VLAN header")
	}
}

func TestPairedHardwareVLANInsertion(t *testing.T) {
	m, mem, link, uid, uar, sq, rtc, target, root, group := userEntryFixture(t)
	m.SetPairedUplinks(true)
	stc := binary.BigEndian.Uint32(m.hwsLeaves[resourceKey{hwsRTC, rtc}].context[32:])
	mustCommand(t, m, 0xa01, stcModify(uid, stc, 3, 11, 6, 0x44000602))
	frame := ethernetFrame()
	tagged := append(bytes.Clone(frame[:12]), 0x81, 0, 0, 1)
	tagged = append(tagged, frame[12:]...)
	w := gtaWQE(sq, rtc, 0, false, frame)
	binary.BigEndian.PutUint32(w[20:], 3<<29)
	clear(w[36:40])
	binary.BigEndian.PutUint32(w[92:], 0x81000001)
	userPostGTA(t, m, mem, uar, sq, w)
	mustCommand(t, m, 0x936, entryJump(0, root, group, target))
	if _, err := m.forwardSwitch(switchPacket{frame: frame}); err != nil {
		t.Fatal(err)
	}
	if len(link.tx) != 1 || !bytes.Equal(link.tx[0], tagged) {
		t.Fatal("wire frame missing VLAN header")
	}
}
