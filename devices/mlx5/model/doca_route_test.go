// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"testing"

	"github.com/nvidia-dev/vmctl/devices/flowactions"
	"github.com/nvidia-dev/vmctl/internal/diagnostic"
)

// DOCA 3.4.0112 emitted this request for two MAC SETs and ADD IPv4 TTL -1.
// Keep the command, not a hand-built substitute, as the firmware regression.
func TestDOCARouteCapturedPatternQueued(t *testing.T) {
	m, mem, link, uid, uar, sq, rtc, target, root, group := userEntryFixture(t)
	request, err := os.ReadFile("testdata/doca-route-pattern.bin")
	if err != nil {
		t.Fatal(err)
	}
	binary.BigEndian.PutUint16(request[2:], uid)
	pat := mustCommand(t, m, 0xa00, request)
	pd := get32(m.objects[resourceKey{0x904, sq}].context[48:], "wq", "pd")
	arg := mustCommand(t, m, 0xa00, argRequest(uid, pd, 0))
	sid := binary.BigEndian.Uint32(m.hwsLeaves[resourceKey{hwsRTC, rtc}].context[32:])
	st := stcModify(uid, sid, 5, 0x0e, 6, pat)
	binary.BigEndian.PutUint32(st[52:], arg)
	mustCommand(t, m, 0xa01, st)
	w := argWQE(sq, arg, 0, 0)
	for i, value := range []uint32{0x10, 0x02dca000, 0x55, 0x02dca000, 0xff} {
		binary.BigEndian.PutUint32(w[68+i*8:], value)
	}
	userPostGTA(t, m, mem, uar, sq, w)
	frame := patternUDP(t)
	original := bytes.Clone(frame)
	edit := gtaWQE(sq, rtc, 2, false, frame)
	binary.BigEndian.PutUint32(edit[20:], 3<<29)
	binary.BigEndian.PutUint32(edit[32:], 5)
	clear(edit[36:40])
	userPostGTA(t, m, mem, uar, sq, edit)
	mustCommand(t, m, 0x936, entryJump(0, root, group, target))
	if _, err := m.forwardSwitch(switchPacket{source: 0, frame: frame}); err != nil {
		t.Fatal(err)
	}
	expected := bytes.Clone(frame)
	copy(expected[:12], []byte{2, 0xdc, 0xa0, 0, 0, 0x10, 2, 0xdc, 0xa0, 0, 0, 0x55})
	expected[22] = 63
	binary.BigEndian.PutUint16(expected[24:], 0x3c9b)
	if len(link.tx) != 1 || !bytes.Equal(link.tx[0], expected) || !bytes.Equal(frame, original) {
		t.Fatalf("route packets=%x; want=%x; source=%x", link.tx, expected, frame)
	}
}

func TestDOCARewriteChecksumsAndAtomicity(t *testing.T) {
	for _, tcp := range []bool{false, true} {
		for _, zero := range []bool{false, true} {
			frame := patternUDP(t)
			field, cs := byte(0xb), 40
			if tcp {
				field, cs = 8, 50
				frame[23] = 6
				frame[46] = 0x50
			}
			if zero {
				binary.BigEndian.PutUint16(frame[cs:], 0)
			} else {
				binary.BigEndian.PutUint16(frame[cs:], 0x1234)
			}
			ops := [][8]byte{{0x10, field, 0, 16}, {0x10, field + 1, 0, 16}}
			args := make([]byte, 16)
			binary.BigEndian.PutUint32(args[4:], 20003)
			binary.BigEndian.PutUint32(args[12:], 20004)
			edit := &patternEdit{pattern: &hwsLeaf{pattern: ops}, argument: &hwsLeaf{argData: args}}
			p := flowPacket{frame: frame}
			before := bytes.Clone(frame)
			match := packetMatch(frame)
			if p.applyRoutingPattern(edit, &match) != nil {
				t.Fatal("port rewrite rejected")
			}
			if binary.BigEndian.Uint16(p.frame[34:]) != 20003 || binary.BigEndian.Uint16(p.frame[36:]) != 20004 {
				t.Fatal("wrong ports")
			}
			// Independent one's-complement residual comparison, including invalid
			// input checksums: a rewrite must preserve the original residual.
			residual := func(f []byte) uint16 {
				sum := uint32(binary.BigEndian.Uint16(f[34:])) + uint32(binary.BigEndian.Uint16(f[36:])) + uint32(binary.BigEndian.Uint16(f[cs:]))
				for sum>>16 != 0 {
					sum = (sum & 65535) + (sum >> 16)
				}
				return uint16(sum)
			}
			if !tcp && zero {
				if binary.BigEndian.Uint16(p.frame[cs:]) != 0 {
					t.Fatal("disabled UDP checksum enabled")
				}
			} else if residual(p.frame) != residual(frame) {
				t.Fatal("transport checksum residual changed")
			}
			if !bytes.Equal(frame, before) || !bytes.Equal(p.frame[14:34], frame[14:34]) {
				t.Fatal("source or IPv4 header changed")
			}
			bad := bytes.Clone(frame)
			if tcp {
				bad[23] = 17
			} else {
				bad[23] = 6
				bad[46] = 0x50
			}
			p = flowPacket{frame: bad}
			match = packetMatch(bad)
			originalMatch := match
			if p.applyRoutingPattern(edit, &match) == nil || !bytes.Equal(p.frame, bad) || match != originalMatch {
				t.Fatal("protocol mismatch partially applied")
			}
		}
	}
}

func TestDOCATTLAddWrapAndChecksum(t *testing.T) {
	for _, ttl := range []byte{0, 1, 64, 255} {
		frame := patternUDP(t)
		frame[22] = ttl
		p := flowPacket{frame: frame}
		match := packetMatch(frame)
		edit := &patternEdit{pattern: &hwsLeaf{pattern: [][8]byte{{0x20, 0xa, 0, 8}}}, argument: &hwsLeaf{argData: []byte{0, 0, 0, 0, 0, 0, 0, 255}}}
		if p.applyRoutingPattern(edit, &match) != nil || p.frame[22] != ttl-1 {
			t.Fatalf("TTL %d did not wrap", ttl)
		}
		if !bytes.Equal(p.frame[34:], frame[34:]) {
			t.Fatal("TTL changed transport bytes")
		}
		if get(match[:], "fte_match_set_lyr_2_4", "ttl_hoplimit") != uint64(ttl-1) {
			t.Fatal("downstream TTL match stale")
		}
		sum := func(f []byte) uint32 {
			n := uint32(binary.BigEndian.Uint16(f[22:])) + uint32(binary.BigEndian.Uint16(f[24:]))
			for n>>16 != 0 {
				n = (n & 65535) + (n >> 16)
			}
			return n
		}
		if sum(frame) != sum(p.frame) {
			t.Fatal("TTL changed IPv4 checksum residual")
		}
	}
}

func TestDOCAPatternRetainsLibraryDiagnostic(t *testing.T) {
	frame := patternUDP(t)
	p := flowPacket{frame: frame}
	match := packetMatch(frame)
	before := match
	edit := &patternEdit{
		pattern:  &hwsLeaf{pattern: [][8]byte{{0x10, 8, 0, 16}}}, // TCP SET on UDP.
		argument: &hwsLeaf{argData: make([]byte, 8)},
	}
	err := p.applyRoutingPattern(edit, &match)
	var detail *diagnostic.Error
	want := "Packet edit is invalid\n  field: TCP source port\n  condition: transport protocol for port edit\n  expected: 6\n  actual: 17\n  system error: unsupported packet shape"
	if !errors.Is(err, flowactions.ErrInvalidPacket) || !errors.As(err, &detail) || err.Error() != want {
		t.Fatalf("packet diagnostic = %v; want %s", err, want)
	}
	if match != before || p.owned || !bytes.Equal(p.frame, frame) {
		t.Fatal("rejected library edit published packet or metadata")
	}
	edit.offset = 8
	err = p.applyRoutingPattern(edit, &match)
	want = "mlx5 pattern arguments are out of bounds\n  argument offset: 8\n  required bytes: 8\n  available bytes: 8"
	if err == nil || err.Error() != want {
		t.Fatalf("argument diagnostic = %v; want %s", err, want)
	}
}

func TestDOCAActionsPreserveLegacyDrop(t *testing.T) {
	m, entry := allocationWalkModel()
	entry.pattern = patternReviewEdit([][8]byte{{0x10, 0x15, 0, 0}}, 0x01020304)
	frame := patternUDP(t)
	frame[14] = 0x46 // The existing IPv4 address action rejects IP options.
	before := bytes.Clone(frame)
	packet := flowPacket{frame: frame}
	input := packetMatch(frame)
	hit, output, end, err := m.walkPacketFlowResult(1, input, nil, &packet)
	if err != nil || hit != nil || end != flowDrop || output != input || !bytes.Equal(packet.frame, before) {
		t.Fatalf("legacy packet rejection changed: hit=%p end=%v err=%v", hit, end, err)
	}
}

func TestDOCAActionsPreserveLegacyReverseCopyBack(t *testing.T) {
	m, entry := allocationWalkModel()
	frame, match := reverseCopyBackInput(t, false)
	entry.pattern = chainReviewPattern(reverseCopyBackPattern(t, 0), reverseCopyBackArgs())
	packet := flowPacket{frame: frame}
	hit, _, end, err := m.walkPacketFlowResult(1, match, nil, &packet)
	expected := reverseTranslationExpected(t, reverseSaveFrame(t, false), 64)
	if err != nil || hit != entry || end != flowHit || !bytes.Equal(packet.frame, expected) {
		t.Fatalf("legacy reverse copy-back changed: hit=%p end=%v err=%v packet=%x", hit, end, err, packet.frame)
	}
}
