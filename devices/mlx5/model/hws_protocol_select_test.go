// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/binary"
	"os"
	"testing"
)

func protocolDefiner62(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile("testdata/ip-protocol-definer17-61.bin")
	if err != nil {
		t.Fatal(err)
	}
	binary.BigEndian.PutUint16(raw[2:], 0)
	return raw
}
func TestHWSProtocolCapturedQueue(t *testing.T) {
	m, mem, link, sq, old, table := offsetFixture(t)
	did := mustCommand(t, m, 0xa00, protocolDefiner62(t))
	def := m.hwsLeaves[resourceKey{hwsDefiner, did}]
	frame := tupleFrame58(false, false)
	tag, selectorErr := m.selectTag(def, packetMatch(frame))
	var expected [44]byte
	expected[19], expected[21] = 17, 16
	if selectorErr != nil || tag != expected {
		t.Fatalf("captured protocol tag%x valid=%v", tag, selectorErr)
	}
	original := m.hwsLeaves[resourceKey{hwsRTC, old}]
	in := hwsRequest(0, hwsRTC, 0, 144)
	copy(in[16:], original.context[:])
	in[32] = 0x10
	in[37] = 0
	in[39] = 1
	binary.BigEndian.PutUint32(in[44:], did)
	rtc := mustCommand(t, m, 0xa00, in)
	mustCommand(t, m, 0x93c, rtcBind(0, table, 0, rtc))
	w, err := os.ReadFile("testdata/ip-protocol-wqe-61.bin")
	if err != nil {
		t.Fatal(err)
	}
	binary.BigEndian.PutUint32(w[:4], 0x2c)
	binary.BigEndian.PutUint32(w[4:], sq<<8|8)
	binary.BigEndian.PutUint32(w[12:], rtc)
	for i := 0; i < 5; i++ {
		value := uint32(i)
		if i == 0 {
			value = 4 << 29
		}
		binary.BigEndian.PutUint32(w[20+4*i:], value)
	}
	if !bytes.Equal(w[96:], expected[:32]) {
		t.Fatalf("captured rule tag%x", w[96:])
	}
	postGTA(t, m, mem, sq, w)
	if len(m.hwsLeaves[resourceKey{hwsRTC, rtc}].entries) != 1 {
		t.Fatal("captured normal-hash rule rejected")
	}
	for _, name := range []string{"UDP", "TCP", "IPv6UDP", "fragment", "differentProtocol"} {
		b := tupleFrame58(false, false)
		want := name == "UDP" || name == "fragment"
		switch name {
		case "TCP":
			b = tupleFrame58(false, true)
		case "IPv6UDP":
			b = tupleFrame58(true, false)
		case "fragment":
			binary.BigEndian.PutUint16(b[20:], 0x2000)
		case "differentProtocol":
			b[23] = 18
		}
		count := len(link.tx)
		if _, err := m.forwardSwitch(switchPacket{frame: b}); err != nil {
			t.Fatal(err)
		}
		if (len(link.tx) == count+1) != want {
			t.Fatalf("%s packet match=%v want%v", name, len(link.tx) != count, want)
		}
	}
	// Deletion uses the captured key and cannot leave an executable rule.
	del := bytes.Clone(w)
	binary.BigEndian.PutUint32(del[:4], 2<<8|0x2c)
	binary.BigEndian.PutUint32(del[16:], 1<<28)
	clear(del[20:96])
	postGTA(t, m, mem, sq, del)
	count := len(link.tx)
	if _, err := m.forwardSwitch(switchPacket{frame: frame}); err != nil {
		t.Fatal(err)
	}
	if len(link.tx) != count {
		t.Fatal("deleted protocol rule forwarded")
	}
	binary.BigEndian.PutUint32(w[:4], 4<<8|0x2c)
	w[96+19] = 6
	postGTA(t, m, mem, sq, w)
	for _, tcp := range []bool{false, true} {
		count := len(link.tx)
		if _, err := m.forwardSwitch(switchPacket{frame: tupleFrame58(false, tcp)}); err != nil {
			t.Fatal(err)
		}
		if (len(link.tx) == count+1) != tcp {
			t.Fatal("replacement TCP rule protocol discrimination")
		}
	}
}
func TestHWSProtocolSelectorSemantics(t *testing.T) {
	raw := protocolDefiner62(t)
	def := &hwsLeaf{}
	copy(def.context[:], raw[16:])
	m := &Model{}
	for _, name := range []string{"v4UDP", "v4TCP", "v4Fragment", "v6UDP", "v6Fragment", "v6Extension", "nonIP", "shortV4", "shortV6"} {
		t.Run(name, func(t *testing.T) {
			frame := tupleFrame58(false, false)
			protocol, family := byte(17), byte(16)
			switch name {
			case "v4TCP":
				frame = tupleFrame58(false, true)
				protocol = 6
			case "v4Fragment":
				binary.BigEndian.PutUint16(frame[20:], 1)
			case "v6UDP":
				frame = tupleFrame58(true, false)
				family = 0
			case "v6Fragment":
				frame = tupleFrame58(true, false)
				frame[20] = 44
				protocol, family = 44, 0
			case "v6Extension":
				frame = tupleFrame58(true, false)
				frame[20] = 60
				protocol, family = 60, 0
			case "nonIP":
				binary.BigEndian.PutUint16(frame[12:], 0x88b5)
				protocol, family = 0, 0
			case "shortV4":
				frame = frame[:33]
				protocol, family = 0, 0
			case "shortV6":
				frame = tupleFrame58(true, false)[:53]
				protocol, family = 0, 0
			}
			parsed := packetMatch(frame)
			tag, selectorErr := m.selectTag(def, parsed)
			var expected [44]byte
			expected[19], expected[21] = protocol, family
			if selectorErr != nil || tag != expected {
				t.Fatalf("protocol tag%x want%x", tag, expected)
			}
			partial := *def
			partial.context[115] = 0xf0
			got, selectorErr := m.selectTag(&partial, parsed)
			expected[19] &= 0xf0
			if selectorErr != nil || got != expected {
				t.Fatal("partial protocol mask")
			}
			before := packetMatch(tupleFrame58(false, true))
			binary.BigEndian.PutUint32(before[232:], 0x81234567)
			p := flowPacket{frame: frame, registerA: 0x12345678, registerB: 0xdeadbeef, flowTag: 0xabcdef}
			if !p.refresh(&before) || !bytes.Equal(before[:64], parsed[:64]) || binary.BigEndian.Uint32(before[232:]) != 0x81234567 || p.registerA != 0x12345678 || p.registerB != 0xdeadbeef || p.flowTag != 0xabcdef {
				t.Fatal("protocol reparse state")
			}
			for _, field := range []byte{56, 60, 76, 80} {
				bad := *def
				clear(bad.context[96:])
				bad.context[51] = field
				bad.context[127] = 255
				if _, selectorErr := m.selectTag(&bad, parsed); selectorErr == nil {
					t.Fatalf("unsupported byte%d", field)
				}
			}
		})
	}
	// An unrelated inner protocol must never supply the outer selector.
	match := packetMatch(tupleFrame58(false, false))
	set(match[128:], "fte_match_set_lyr_2_4", "ip_protocol", 6)
	tag, selectorErr := m.selectTag(def, match)
	if selectorErr != nil || tag[19] != 17 {
		t.Fatal("inner protocol aliased outer")
	}
}

func TestKernelSourceSQSelector(t *testing.T) {
	m, _ := sfManager(t)
	def := &hwsLeaf{}
	// DW 29 places the source SQ in the low 24 bits. Its first byte
	// contains unrelated flags and must not alias the SQ.
	def.context[35] = 29
	copy(def.context[117:120], []byte{0xff, 0xff, 0xff})
	for _, sq := range []uint64{0, 0x123456, 0x123457, 0xffffff} {
		var match [512]byte
		match[64] = 0xff
		set(match[64:], "fte_match_set_misc", "source_sqn", sq)
		var want [44]byte
		binary.BigEndian.PutUint32(want[20:24], uint32(sq))
		for _, extract := range []func(*hwsLeaf, [512]byte, byte) ([44]byte, error){m.selectTagFormat, m.selectTagFormatLegacy} {
			got, err := extract(def, match, 4)
			if err != nil || got != want {
				t.Fatalf("SQ %#x: got %x, want %x, err %v", sq, got, want, err)
			}
		}
	}
	def.context[116] = 0xff
	if _, err := m.selectTag(def, [512]byte{}); err == nil {
		t.Fatal("accepted unrelated source flags")
	}
}

func TestKernelBridgeVIDSelector(t *testing.T) {
	m, _ := sfManager(t)
	def := &hwsLeaf{}
	def.context[35] = 2
	def.context[118], def.context[119] = 0x0f, 0xff
	var match [512]byte
	set(match[:], "fte_match_set_lyr_2_4", "first_prio", 7)
	set(match[:], "fte_match_set_lyr_2_4", "first_cfi", 1)
	set(match[:], "fte_match_set_lyr_2_4", "first_vid", 0xabc)
	for _, extract := range []func(*hwsLeaf, [512]byte, byte) ([44]byte, error){m.selectTagFormat, m.selectTagFormatLegacy} {
		got, err := extract(def, match, 4)
		if err != nil || binary.BigEndian.Uint16(got[22:24]) != 0xabc {
			t.Fatalf("VID: got %x, err %v", got, err)
		}
	}
	def.context[118] = 0xff
	if _, err := m.selectTag(def, match); err == nil {
		t.Fatal("accepted unsupported priority bits")
	}
}
