// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/binary"
	"os"
	"testing"

	"github.com/NVIDIA/vmctl/devices/mlx5/internal/statistics"
)

// Replay the actual inline SET rejected during OVS's TTL routing offload.
// The STC contains the ff template; each rule takes its value from STE DW7.
func TestDOCAOVSInlineTTLCapturedCommand(t *testing.T) {
	for _, value := range []uint32{63, 0} {
		m, mem, link, uid, uar, sq, rtc, target, root, group := userEntryFixture(t)
		stats := &statistics.Collection{}
		m.SetStatistics(stats)
		request, err := os.ReadFile("testdata/doca-ovs-ttl-stc.bin")
		if err != nil {
			t.Fatal(err)
		}
		sid := binary.BigEndian.Uint32(m.hwsLeaves[resourceKey{hwsRTC, rtc}].context[32:36])
		binary.BigEndian.PutUint16(request[2:4], uid)
		binary.BigEndian.PutUint32(request[8:12], sid)
		binary.BigEndian.PutUint32(request[12:16], 5)
		mustCommand(t, m, 0xa01, request)
		before := m.hwsLeaves[resourceKey{hwsSTC, sid}].actions[5]
		frame := patternUDP(t)
		original := bytes.Clone(frame)
		w := gtaWQE(sq, rtc, 0, false, frame)
		binary.BigEndian.PutUint32(w[20:], 3<<29)
		binary.BigEndian.PutUint32(w[32:], 5)
		clear(w[36:40])
		binary.BigEndian.PutUint32(w[92:], value)
		userPostGTA(t, m, mem, uar, sq, w)
		if mem.data[0x4003f] != 0 {
			t.Fatal("inline SET GTA rejected")
		}
		mustCommand(t, m, 0x936, entryJump(0, root, group, target))
		if _, err := m.forwardSwitch(switchPacket{source: 0, frame: frame}); err != nil {
			t.Fatal(err)
		}
		if stats.Snapshot()["pf"]["rewrite_transactions"] != 1 {
			t.Fatal("shared executor counter did not advance")
		}
		if len(link.tx) != 1 || link.tx[0][22] != byte(value) || !bytes.Equal(frame, original) {
			t.Fatalf("TTL %d: packets=%x", value, link.tx)
		}
		residual := func(f []byte) uint32 {
			sum := uint32(0)
			for i := 14; i < 34; i += 2 {
				sum += uint32(binary.BigEndian.Uint16(f[i:]))
			}
			for sum>>16 != 0 {
				sum = (sum & 65535) + (sum >> 16)
			}
			return sum
		}
		if residual(frame) != residual(link.tx[0]) || !bytes.Equal(frame[26:], link.tx[0][26:]) {
			t.Fatal("inline TTL changed checksum residual or unrelated bytes")
		}
		packet := flowPacket{frame: frame}
		_, match, _, err := m.walkPacketFlowResult(target, packetMatch(frame), nil, &packet)
		if err != nil {
			t.Fatal(err)
		}
		if get(match[:], "fte_match_set_lyr_2_4", "ttl_hoplimit") != uint64(value) {
			t.Fatal("parsed TTL was not updated")
		}
		if m.hwsLeaves[resourceKey{hwsSTC, sid}].actions[5] != before {
			t.Fatal("STE value mutated shared STC")
		}
	}
}

func TestDOCATTLSetPatternIsNotNAT64(t *testing.T) {
	m, _, _, uid, _, _, _, _, _, _ := userEntryFixture(t)
	in := hwsRequest(uid, hwsPattern, 0, 56)
	in[32] = 1
	copy(in[48:], []byte{0x10, 0x0a, 0, 8})
	id := mustCommand(t, m, 0xa00, in)
	leaf := m.hwsLeaves[resourceKey{hwsPattern, id}]
	if !leaf.prepareRewrite() {
		t.Fatal("ordinary TTL SET selected legacy NAT64")
	}
}

func TestDOCAOwnedRewriteAtomicAndAllocationFree(t *testing.T) {
	frame := allocationTCPFrame(1500)
	edit := patternReviewEdit([][8]byte{{0x10, 1, 0, 0}, {0x20, 0xa, 0, 8}}, 0x02123456, 255)
	edit.pattern.prepareRewrite()
	initial := packetMatch(frame)
	original := bytes.Clone(frame)
	allocations := testing.AllocsPerRun(100, func() {
		copy(frame, original)
		p := flowPacket{frame: frame, owned: true}
		match := initial
		if err := p.applyRewritePattern(edit, &match); err != nil {
			t.Fatal(err)
		}
		if &p.frame[0] != &frame[0] || p.frame[22] != 63 {
			t.Fatal("owned packet copied or TTL edit missing")
		}
	})
	if allocations != 0 {
		t.Fatalf("owned rewrite allocations=%v; want zero", allocations)
	}
	// A later invalid edit must not publish an earlier MAC edit even on owned
	// input. Parsed state and the packet buffer must both remain unchanged.
	bad := patternReviewEdit([][8]byte{{0x10, 1, 0, 0}, {0x10, 0xb, 0, 16}}, 0x02123456, 55)
	copy(frame, original)
	frame[23] = 1 // Port rewrites do not apply to ICMP.
	invalidFrame := bytes.Clone(frame)
	invalidMatch := packetMatch(frame)
	p := flowPacket{frame: frame, owned: true}
	match := invalidMatch
	if err := p.applyRewritePattern(bad, &match); err == nil {
		t.Fatal("port edit on ICMP succeeded")
	}
	if !bytes.Equal(frame, invalidFrame) || match != invalidMatch {
		t.Fatal("owned rewrite failure published partial state")
	}
	// Compiled operations must continue reading current ARG values.
	copy(frame, original)
	p = flowPacket{frame: frame, owned: true}
	match = initial
	binary.BigEndian.PutUint32(edit.argument.argData[12:], 254)
	if err := p.applyRewritePattern(edit, &match); err != nil {
		t.Fatal(err)
	}
	if p.frame[22] != 62 {
		t.Fatal("compiled plan retained stale arguments")
	}
}

func TestDOCAInlineTTLRejectsInvalidDescriptorAtomically(t *testing.T) {
	m, _, _, uid, _, _, rtc, _, _, _ := userEntryFixture(t)
	sid := binary.BigEndian.Uint32(m.hwsLeaves[resourceKey{hwsRTC, rtc}].context[32:36])
	request, err := os.ReadFile("testdata/doca-ovs-ttl-stc.bin")
	if err != nil {
		t.Fatal(err)
	}
	binary.BigEndian.PutUint16(request[2:], uid)
	binary.BigEndian.PutUint32(request[8:], sid)
	binary.BigEndian.PutUint32(request[12:], 5)
	mustCommand(t, m, 0xa01, request)
	before := m.hwsLeaves[resourceKey{hwsSTC, sid}].actions[5]
	for _, change := range []struct {
		at   int
		mask byte
	}{{34, 1}, {48, 0x80}, {49, 0x80}, {50, 8}, {51, 1}, {56, 1}} {
		bad := bytes.Clone(request)
		bad[change.at] ^= change.mask
		ownerStatus(t, m, 0xa01, bad, 16, 3)
		if m.hwsLeaves[resourceKey{hwsSTC, sid}].actions[5] != before {
			t.Fatal("invalid inline descriptor changed active configuration")
		}
	}
	bad := bytes.Clone(request)
	binary.BigEndian.PutUint16(bad[2:], steeringUID(t, m))
	ownerStatus(t, m, 0xa01, bad, 16, 3)
}

func TestDOCARewriteRequiresPacketPattern(t *testing.T) {
	frame := patternUDP(t)
	original := bytes.Clone(frame)
	packet := flowPacket{frame: frame, owned: true}
	match := packetMatch(frame)
	originalMatch := match
	edit := patternReviewEdit([][8]byte{{0x60}}, 0)
	err := packet.applyRewritePattern(edit, &match)
	if err == nil || err.Error() != "mlx5 pattern is not a packet rewrite" {
		t.Fatalf("unexpected diagnostic: %v", err)
	}
	if !bytes.Equal(frame, original) || match != originalMatch {
		t.Fatal("rejected pattern modified packet or parsed state")
	}
}
