// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package model

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"strings"
	"testing"
	"time"

	"github.com/NVIDIA/vmctl/devices/mlx5/packet"
)

func TestPairedSwitchNegotiationAndWire(t *testing.T) {
	a, mem, p0, uid, uar, sq, rtc, target, root, group := userEntryFixture(t)
	b, _, p1, _, _, _, _, _, _, _ := userEntryFixture(t)
	poll, transition := pairSwitches(t, a, b, mem)
	stc := binary.BigEndian.Uint32(a.hwsLeaves[resourceKey{hwsRTC, rtc}].context[32:36])
	cmd := stcModify(uid, stc, 1, 0x86, 3, 0)
	cmd[52] = 0x80
	binary.BigEndian.PutUint16(cmd[48:], MaxVFs+3)
	ownerStatus(t, a, 0xa01, cmd, 16, 3)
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
	// Linux installs the paired send-queue rule on PF1 for PF0's SF30.
	const remoteSF = SFBaseID + 30
	a.sfSupported = true
	mustCommand(t, a, opAllocSF, sfRequest(remoteSF, 16))
	poll()
	sfTable, sfGroup := switchTestTable(t, b, 4)
	in := make([]byte, 840)
	in[16] = 4
	binary.BigEndian.PutUint32(in[20:], sfTable)
	set(in[64:], "flow_context", "group_id", uint64(sfGroup))
	set(in[64:], "flow_context", "action", 4)
	set(in[64:], "flow_context", "destination_list_size", 1)
	binary.BigEndian.PutUint32(in[832:], remoteSF)
	in[836] = 0x80
	binary.BigEndian.PutUint16(in[838:], a.multi.localID())
	mustCommand(t, b, 0x936, in)
	remoteRule := b.tables[sfTable].entries[0]
	transition(0x840)
	mustCommand(t, a, 0x104, sfRequest(remoteSF, 16))
	sf := a.sfFor(remoteSF)
	mustCommand(t, sf.model, 0x104, make([]byte, 16))
	sf.model.initialized = true
	frameToSF := ethernetFrame()
	if !b.multi.sendFrame(frameToSF, remoteRule, [512]byte{}, &flowEvaluation{}) {
		t.Fatal("peer rejected the allocated SF")
	}
	poll()
	if rx := sf.model.link.(*sfPacketLink).rx; len(rx) != 1 || !bytes.Equal(rx[0], frameToSF) {
		t.Fatalf("remote SF received %d packets", len(rx))
	}
	// Reusing the same SF number must not transfer an old forwarding rule.
	mustCommand(t, a, 0x105, sfRequest(remoteSF, 16))
	sf.model.initialized = false
	mustCommand(t, sf.model, 0x105, make([]byte, 16))
	mustCommand(t, a, opDeallocSF, sfRequest(remoteSF, 16))
	mustCommand(t, a, opAllocSF, sfRequest(remoteSF, 16))
	poll()
	if b.multi.sendFrame(frameToSF, remoteRule, [512]byte{}, &flowEvaluation{}) {
		t.Fatal("stale rule addressed a new SF allocation")
	}

	// CREATE_LAG alone leaves two independent action namespaces.
	ownerStatus(t, a, 0xa00, definer, 16, 3)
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
	poll()
	ownerStatus(t, a, 0xa00, definer, 16, 0)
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
	drops := 0
	a.ResourceTrace = func(format string, args ...any) {
		if strings.Contains(format, "packet-drop") {
			drops++
		}
	}
	forward()
	forward()
	if drops != 1 {
		t.Fatalf("stale traces=%d", drops)
	}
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
	m.ConfigureHostFunctions(nil, true, false, 2, [6]byte{})
	m.SetPairedUplinks(true)
	m.enabled = true
	in := make([]byte, 16)
	in[7], in[8] = 0x40, 0x80
	ownerStatus(t, m, 0x100, in, 4112, 0)
	in[7] = 0x41
	ownerStatus(t, m, 0x100, in, 4112, 3)
	in[7], in[11] = 0x40, 1
	ownerStatus(t, m, 0x100, in, 4112, 3)
	m.hostFunctions.count = 1
	if !allZero(ownerStatus(t, m, 0x100, in, 4112, 0)) {
		t.Fatal("VF advertised unsupported general-2 capabilities")
	}
	for _, at := range []int{7, 9, 10, 11, 12, 15} {
		bad := bytes.Clone(in)
		bad[at]++
		ownerStatus(t, m, 0x100, bad, 4112, 3)
	}
	m.hostFunctions.count = 0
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

func pairSwitches(t *testing.T, a, b *Model, mem *memory) (func(), func(uint16)) {
	t.Helper()
	return pairWithTransport(t, a, b, mem, &hostFunctionPeers{})
}
func pairWithTransport(t *testing.T, a, b *Model, mem *memory, left *hostFunctionPeers) (func(), func(uint16)) {
	t.Helper()
	*left = hostFunctionPeers{id: "a", role: "dpu", connected: true, capacity: 16}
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

	return poll, transition
}

func TestRemoteFDBWithoutLocalRoot(t *testing.T) {
	a, mem, p0 := packetFixture(t)
	b, secondary, p1 := packetFixture(t)
	poll, transition := pairSwitches(t, a, b, mem)
	a.sfSupported = true
	root, group := switchTestTable(t, a, 4)
	switchTestRule(t, a, root, group, 0, b.managerVport(), 1, 0, 0xffff)
	switchTestRule(t, a, root, group, 1, 0xffff, 0, 0, 0xffff)
	transition(0x840)
	bind := make([]byte, 64)
	bind[16], bind[28] = 4, 0x80
	binary.BigEndian.PutUint32(bind[20:], root)
	binary.BigEndian.PutUint16(bind[30:], a.multi.localID())
	mustCommand(t, b, 0x92f, bind)
	if b.fdbRoot != 0 {
		t.Fatal("fixture unexpectedly has a local FDB")
	}
	// A Scout ACK on the secondary SQ must follow the primary's rule.
	frame := allocationTCPFrame(54)
	copy(frame, []byte{0x52, 0x54, 0, 0x30, 0, 2})
	binary.BigEndian.PutUint16(frame[34:], 46474)
	binary.BigEndian.PutUint16(frame[36:], 8080)
	binary.BigEndian.PutUint32(frame[42:], 520868911)
	frame[47] = 0x11
	checksumPacket(frame, 0xc0)
	copy(secondary.data[0x60000:], frame)
	w := secondary.data[0x50000:0x50040]
	w[3], w[11] = 0xa, 8
	binary.BigEndian.PutUint32(w[4:], 1<<8|3)
	binary.BigEndian.PutUint32(w[32:], uint32(len(frame)))
	binary.BigEndian.PutUint32(w[36:], 0x144)
	binary.BigEndian.PutUint64(w[40:], 0x60000)
	binary.BigEndian.PutUint32(secondary.data[0x30014:], 1)
	if ok, err := b.transmit(1, b.objects[resourceKey{0x904, 1}]); err != nil || !ok {
		t.Fatalf("send: %v %v", ok, err)
	}
	check := func(path string) {
		t.Helper()
		if err := b.HandleEvents(); err != nil {
			t.Fatal(err)
		}
		poll()
		if len(p0.tx) != 1 || len(p1.tx) != 0 || !bytes.Equal(p0.tx[0], frame) {
			t.Errorf("%s: primary=%d secondary=%d, want only primary", path, len(p0.tx), len(p1.tx))
		}
		p0.tx, p1.tx = nil, nil
	}
	check("SQ")
	p1.rx = append(p1.rx, bytes.Clone(frame))
	check("wire RX")
}

// The captured bucket rule used STC 15 (JUMP_TO_FT). Both managers can
// allocate that offset with different destinations. Follow the bound root
// through both lookups instead of testing only the terminal wire action.
func TestSharedFDBBucketJumpOwnership(t *testing.T) {
	a, mem, p0, uid, _, sq, old, target, _, _ := userEntryFixture(t)
	b, _, p1, buid, _, _, _, _, _, _ := userEntryFixture(t)
	poll, transition := pairSwitches(t, a, b, mem)
	transition(0x840)
	// Allocate the primary root after pairing so the peer has its lease.
	root, group := switchTestTable(t, a, 4)
	// DOCA binds immediately after SET_FLOW_TABLE_ROOT on the primary.
	// No intervening event-loop turn is guaranteed on either PF.
	bind := make([]byte, 64)
	bind[16], bind[28] = 4, 0x80
	binary.BigEndian.PutUint32(bind[20:], root)
	binary.BigEndian.PutUint16(bind[30:], a.multi.localID())
	mustCommand(t, b, 0x92f, bind)
	poll()
	pool := func(m *Model, owner uint16, dest uint32) uint32 {
		t.Helper()
		req := hwsRequest(owner, hwsSTC, 0, 144)
		req[12], req[33] = 5, 0xb
		id := mustCommand(t, m, 0xa00, req)
		mustCommand(t, m, 0xa01, stcModify(owner, id, 15, 0x82, 3, dest))
		return id
	}
	// A local offset on the secondary must never take precedence.
	other := graphTable(t, b, buid, 2, true)
	pool(b, buid, other)
	next := graphTable(t, a, uid, 2, true)
	if next == other {
		t.Fatal("fixture requires different jump targets")
	}
	stc := pool(a, uid, next)
	for i, pos := range []byte{0, 3, 5, 6, 7} {
		if i != 1 {
			mustCommand(t, a, 0xa01, stcModify(uid, stc, uint32(i), 0, pos, 0))
		}
	}
	desc, err := hex.DecodeString(pairedEthernetDefiner)
	if err != nil {
		t.Fatal(err)
	}
	def := hwsRequest(uid, hwsDefiner, 0, 144)
	copy(def[16:], desc)
	secondaryDef := hwsRequest(buid, hwsDefiner, 0, 144)
	copy(secondaryDef[16:], desc)
	ownerStatus(t, b, 0xa00, secondaryDef, 16, 3)
	req := rtcRequest(t, a, uid, 0xb)
	copy(req[32:36], a.hwsLeaves[resourceKey{hwsRTC, old}].context[16:20])
	binary.BigEndian.PutUint32(req[44:], mustCommand(t, a, 0xa00, def))
	binary.BigEndian.PutUint32(req[48:], stc)
	rtc := mustCommand(t, a, 0xa00, req)
	mustCommand(t, a, 0x93c, rtcBind(uid, target, 0, rtc))
	mustCommand(t, a, 0x93c, rtcBind(uid, next, 0, old))
	mustCommand(t, a, 0x936, entryJump(0, root, group, target))
	frame := allocationTCPFrame(54)
	var metadata [32]byte
	metadata[19], metadata[25], metadata[26], metadata[27] = 0xb, 2, 0xa3, 0xa0
	post := func(w []byte) {
		t.Helper()
		apply, err := a.prepareGTA(a.objects[resourceKey{0x904, sq}], w)
		if err != nil {
			t.Fatal(err)
		}
		apply()
	}
	w := gtaWQE(sq, rtc, 0, false, frame)
	binary.BigEndian.PutUint32(w[24:], 15)
	// Masked regular tag from the Scout FIN/ACK, independent of the parser.
	tag, err := hex.DecodeString("000000a00000000b000000000010000000000800000000000000000000000000")
	if err != nil {
		t.Fatal(err)
	}
	copy(w[96:], tag)
	post(w)
	wirePool := binary.BigEndian.Uint32(a.hwsLeaves[resourceKey{hwsRTC, old}].context[32:])
	wire := stcModify(uid, wirePool, 1, 0x86, 3, 0)
	wire[52] = 0x80
	binary.BigEndian.PutUint16(wire[48:], b.multi.localID())
	mustCommand(t, a, 0xa01, wire)
	post(gtaWQE(sq, old, 0, false, frame))
	if _, err := b.forwardSwitch(switchPacket{frame: frame, metadata: &metadata}); err != nil {
		t.Fatal(err)
	}
	poll()
	if len(p0.tx) != 0 || len(p1.tx) != 1 || !bytes.Equal(p1.tx[0], frame) {
		t.Fatalf("primary=%d secondary=%d, want only secondary", len(p0.tx), len(p1.tx))
	}
	// Restoring the secondary's local root must revoke the shared lookup,
	// including already installed entries and lazily restored tag plans.
	local := make([]byte, 64)
	local[16] = 4
	binary.BigEndian.PutUint32(local[20:], b.fdbRoot)
	mustCommand(t, b, 0x92f, local)
	poll()
	ownerStatus(t, a, 0xa00, def, 16, 3)
	did := binary.BigEndian.Uint32(req[44:])
	a.hwsLeaves[resourceKey{hwsDefiner, did}].tagPlans[1] = nil
	if _, err := a.forwardSwitch(switchPacket{frame: frame, metadata: &metadata}); err != nil {
		t.Fatal(err)
	}
	poll()
	if len(p0.tx) != 0 || len(p1.tx) != 1 {
		t.Fatal("revoked bucket rule still forwarded")
	}

}

// A posted command can beat the target publication across the peer socket.
func TestDelayedRemoteRoot(t *testing.T) {
	for _, mode := range []string{"arrival", "timeout", "reset"} {
		t.Run(mode, func(t *testing.T) {
			a, mem, _ := packetFixture(t)
			b, secondary, _ := packetFixture(t)
			poll, transition := pairSwitches(t, a, b, mem)
			transition(0x840)
			// Hold the new inventory on the primary until after the doorbell.
			a.sfSupported = true
			req := make([]byte, 64)
			req[16], req[27] = 4, 3
			root := mustCommand(t, a, 0x930, req)
			d := request(secondary, 0, 0x92f, 16)
			binary.BigEndian.PutUint32(d[4:], 64)
			binary.BigEndian.PutUint64(d[8:], 0x8000)
			chain(secondary, 0x8000, 48, d[60])
			in := secondary.data[0x8000:0x8030]
			in[0], in[12] = 4, 0x80
			binary.BigEndian.PutUint32(in[4:], root)
			binary.BigEndian.PutUint16(in[14:], a.multi.localID())
			signDescriptor(d)
			writeBE(t, b, 0x18, 1)
			if d[63] != 1 || b.multi.pending == nil {
				t.Fatalf("released before publication: status=%d", d[32])
			}
			clear(in)
			switch mode {
			case "timeout":
				b.multi.pending.deadline = time.Time{}
				if err := b.multi.poll(); err != nil {
					t.Fatal(err)
				}
			case "reset":
				a.Reset()
			}
			poll()
			if d[63] != 0 || xor(d) != 0xff {
				t.Fatalf("incomplete command %x", d)
			}
			if mode == "arrival" {
				if d[32] != 0 || b.multi.root != root || b.multi.rootLease != a.tables[root].lease {
					t.Fatalf("bind status=%d root=%d", d[32], b.multi.root)
				}
			} else if d[32] == 0 || b.multi.root != 0 {
				t.Fatalf("%s accepted stale root", mode)
			}
		})
	}
}

func TestPairedDefaultSQOwner(t *testing.T) {
	a, mem, p := packetFixture(t)
	b, _, _ := packetFixture(t)
	pairSwitches(t, a, b, mem)
	a.sfSupported = true
	in := make([]byte, 64)
	in[16], in[27] = 4, 3
	table := mustCommand(t, a, 0x930, in)
	binary.BigEndian.PutUint32(in[20:], table)
	mustCommand(t, a, 0x92f, in)
	g := make([]byte, 1024)
	g[16], g[63] = 4, 2
	binary.BigEndian.PutUint32(g[20:], table)
	binary.BigEndian.PutUint32(g[36:], 7)
	binary.BigEndian.PutUint32(g[128:], 0xffffff)
	binary.BigEndian.PutUint32(g[132:], 0xffffffff)
	group := mustCommand(t, a, 0x933, g)
	for i, owner := range []uint16{b.multi.localID(), a.multi.localID()} {
		f := make([]byte, 840)
		f[16] = 4
		binary.BigEndian.PutUint32(f[20:], table)
		binary.BigEndian.PutUint32(f[32:], uint32(i))
		ctx := f[64:]
		set(ctx, "flow_context", "group_id", uint64(group))
		set(ctx, "flow_context", "action", 4)
		set(ctx, "flow_context", "destination_list_size", 1)
		misc := section(ctx, "flow_context", "match_value")[64:]
		binary.BigEndian.PutUint32(misc, 7)
		binary.BigEndian.PutUint16(misc[4:], owner)
		binary.BigEndian.PutUint32(f[832:], 0xffff)
		mustCommand(t, a, 0x936, f)
		if _, err := a.forwardSwitch(switchPacket{sqn: 7, frame: ethernetFrame()}); err != nil {
			t.Fatal(err)
		}
		if len(p.tx) != i {
			t.Fatalf("owner %d sent %d frames, want %d", owner, len(p.tx), i)
		}
	}
}

func TestPairedRestoreRoot(t *testing.T) {
	a, mem, _ := packetFixture(t)
	b, _, _ := packetFixture(t)
	poll, transition := pairSwitches(t, a, b, mem)
	a.sfSupported = true
	root, _ := switchTestTable(t, a, 4)
	acl, _ := switchTestTable(t, a, 2)
	old := a.tables[root].lease
	if err := a.Freeze(t.Context()); err != nil {
		t.Fatal(err)
	}
	data, err := a.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Deserialize(data); err != nil {
		t.Fatal(err)
	}
	if err := a.Resume(t.Context()); err != nil {
		t.Fatal(err)
	}
	poll()
	if a.egressRoots[a.managerVport()] != acl {
		t.Fatal("lost egress ACL")
	}
	if lease := a.tables[root].lease; lease <= old || b.multi.peer.Target(false, root) != lease {
		t.Fatalf("old=%d restored=%d published=%d", old, lease, b.multi.peer.Target(false, root))
	}
	transition(0x840)
	bind := make([]byte, 64)
	bind[16], bind[28] = 4, 0x80
	binary.BigEndian.PutUint32(bind[20:], root)
	binary.BigEndian.PutUint16(bind[30:], a.multi.localID())
	mustCommand(t, b, 0x92f, bind)
	poll()
	if !a.multi.ownsSharedRoot() {
		t.Fatal("restored root unconfirmed")
	}
	if a.Freeze(t.Context()) == nil || b.Freeze(t.Context()) == nil {
		t.Fatal("active checkpoint allowed")
	}
}

func TestPairedActivationFaults(t *testing.T) {
	for _, mode := range []string{"timeout", "late ack", "reject", "disconnect", "full", "reset"} {
		t.Run(mode, func(t *testing.T) {
			a, mem, _ := packetFixture(t)
			b, _, _ := packetFixture(t)
			left := &hostFunctionPeers{}
			poll, transition := pairWithTransport(t, a, b, mem, left)
			if mode == "reset" || mode == "disconnect" {
				transition(0x840)
				if mode == "reset" {
					a.Reset()
					b.Reset()
				} else {
					left.connected = false
					left.remote.connected = false
				}
				poll()
				if a.multi.active() || b.multi.active() {
					t.Fatal("retained authority")
				}
				return
			}
			if mode == "full" {
				left.capacity = 0
			}
			if mode == "reject" {
				b.multi.generation = ^uint64(0)
			}
			d := request(mem, 0, 0x840, 16)
			d[24], d[26] = 0x80, 2
			signDescriptor(d)
			writeBE(t, a, 0x18, 1)
			if d[63] != 1 || a.multi.pending == nil || a.Freeze(t.Context()) == nil {
				t.Fatal("missing pending command or checkpoint guard")
			}
			if mode == "late ack" {
				if err := b.multi.poll(); err != nil {
					t.Fatal(err)
				}
			}
			if mode == "timeout" || mode == "late ack" {
				a.multi.pending.deadline = time.Time{}
				if err := a.multi.poll(); err != nil {
					t.Fatal(err)
				}
			}
			if mode == "full" {
				poll()
				if d[63] != 1 {
					t.Fatal("completed through full transport")
				}
				left.capacity = 16
			}
			poll()
			if d[63] != 0 || xor(d) != 0xff {
				t.Fatalf("invalid completion %x", d)
			}
			want := mode == "full"
			if (d[32] == 0) != want || a.multi.active() != want || b.multi.active() != want {
				t.Fatalf("status=%d primary=%v secondary=%v", d[32], a.multi.active(), b.multi.active())
			}
		})
	}
}

func TestPairedSecondaryHardwareWire(t *testing.T) {
	a, mem, p0 := packetFixture(t)
	b, secondary, p1, uid, uar, sq, rtc, target, root, group := userEntryFixture(t)
	poll, transition := pairSwitches(t, a, b, mem)
	transition(0x840)
	stc := binary.BigEndian.Uint32(b.hwsLeaves[resourceKey{hwsRTC, rtc}].context[32:])
	cmd := stcModify(uid, stc, 1, 0x86, 3, 0)
	cmd[52] = 0x80
	binary.BigEndian.PutUint16(cmd[48:], a.multi.localID())
	mustCommand(t, b, 0xa01, cmd)
	frame := ethernetFrame()
	userPostGTA(t, b, secondary, uar, sq, gtaWQE(sq, rtc, 0, false, frame))
	mustCommand(t, b, 0x936, entryJump(0, root, group, target))
	if _, err := b.forwardSwitch(switchPacket{frame: frame}); err != nil {
		t.Fatal(err)
	}
	poll()
	if len(p1.tx) != 0 || len(p0.tx) != 1 || !bytes.Equal(p0.tx[0], frame) {
		t.Fatalf("wire counts %d/%d", len(p0.tx), len(p1.tx))
	}
}

func TestPairedKernelMissBeforeHandshake(t *testing.T) {
	a, mem, _ := packetFixture(t)
	b, _, _ := packetFixture(t)
	left := &hostFunctionPeers{}
	poll, transition := pairWithTransport(t, a, b, mem, left)
	left.connected = false
	left.remote.connected = false
	poll()
	a.sfSupported = true
	root, group := switchTestTable(t, a, 4)
	in := make([]byte, 840)
	in[16] = 4
	binary.BigEndian.PutUint32(in[20:], root)
	set(in[64:], "flow_context", "group_id", uint64(group))
	set(in[64:], "flow_context", "action", 4)
	set(in[64:], "flow_context", "destination_list_size", 1)
	in[836] = 0x80
	binary.BigEndian.PutUint16(in[838:], b.multi.localID())
	binary.BigEndian.PutUint32(in[832:], SFBaseID)
	ownerStatus(t, a, 0x936, in, 16, 3)
	binary.BigEndian.PutUint32(in[832:], uint32(b.managerVport()))
	mustCommand(t, a, 0x936, in)
	rule := a.tables[root].entries[0]
	send := func() bool { return a.multi.sendFrame(ethernetFrame(), rule, [512]byte{}, &flowEvaluation{}) }
	if send() {
		t.Fatal("sent before handshake")
	}
	left.connected = true
	left.remote.connected = true
	poll()
	for range 2 {
		transition(0x840)
		if !send() {
			t.Fatal("paired manager rule lost")
		}
		poll()
		transition(0x843)
		if send() {
			t.Fatal("sent after disable")
		}
	}
}

func TestKernelPeerMissSTCAuthority(t *testing.T) {
	m, _ := sfManager(t)
	m.multi = &multiportSwitch{}
	var param [16]byte
	binary.BigEndian.PutUint16(param[:], m.multi.localID()^1)
	binary.BigEndian.PutUint16(param[2:], 0xfffe)
	param[4] = 0x80
	if !m.validSTCDestination(0, 0x85, param[:]) {
		t.Fatal("kernel peer miss rejected before LAG activation")
	}
	if m.validSTCDestination(1, 0x85, param[:]) {
		t.Fatal("user gained access to the sibling manager")
	}
	for _, at := range []int{0, 2, 4, 5} {
		bad := param
		bad[at] ^= 1
		if m.validSTCDestination(0, 0x85, bad[:]) {
			t.Fatalf("invalid peer miss byte %d accepted", at)
		}
	}
}
