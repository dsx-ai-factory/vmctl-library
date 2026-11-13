// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0
package model

import (
	"encoding/binary"
	"reflect"
	"testing"
)

func traceTestFrame() []byte {
	f := make([]byte, 14+20+8)
	binary.BigEndian.PutUint16(f[12:14], 0x800)
	f[14] = 0x45
	binary.BigEndian.PutUint16(f[16:18], 28)
	f[23] = 1
	copy(f[26:30], []byte{10, 137, 0, 212})
	copy(f[30:34], []byte{10, 137, 0, 214})
	f[34] = 8
	binary.BigEndian.PutUint16(f[38:40], 42424)
	binary.BigEndian.PutUint16(f[40:42], 2)
	return f
}
func TestSteeringTraceFilterAndBounds(t *testing.T) {
	m := &Model{}
	frame := traceTestFrame()
	m.beginSteeringTrace(&flowPacket{frame: frame})
	if m.steeringTrace != nil {
		t.Fatal("enabled by default")
	}
	for _, bad := range []string{"true", "10.0.0.1,::1,1", "10.0.0.1,10.0.0.2,65536"} {
		if m.ConfigureSteeringTrace(bad) == nil {
			t.Fatal("accepted", bad)
		}
	}
	if err := m.ConfigureSteeringTrace("10.137.0.212,10.137.0.214,42424"); err != nil {
		t.Fatal(err)
	}
	for n := 0; n < len(frame); n++ {
		if _, ok := traceICMP(frame[:n], m.steeringTrace); ok {
			t.Fatal("matched truncation", n)
		}
	}
	wrong := append([]byte(nil), frame...)
	wrong[39]++
	m.beginSteeringTrace(&flowPacket{frame: wrong})
	if len(m.steeringTrace.traces) != 0 {
		t.Fatal("matched wrong ID")
	}
	m.ruleTrace = &ruleTraceLog{sequence: 42}
	for i := 0; i < 10; i++ {
		binary.BigEndian.PutUint16(frame[40:42], uint16(i))
		p := &flowPacket{frame: frame}
		m.beginSteeringTrace(p)
		for j := 0; j < 300; j++ {
			p.traceState("test", 0, [512]byte{}, "")
		}
	}
	if len(m.steeringTrace.traces) != 8 || len(m.steeringTrace.traces[0].Events) != 256 || !m.steeringTrace.traces[0].Truncated {
		t.Fatal("unbounded trace")
	}
	if first, last := m.steeringTrace.traces[0], m.steeringTrace.traces[7]; first.Sequence != 2 || last.Sequence != 9 || last.Time.IsZero() || last.RuleSequence != 42 {
		t.Fatal("missing rolling trace or correlation", first, last)
	}
	s := m.packetTraceSnapshot()
	m.steeringTrace.traces[0].Events[0].Stage = "changed"
	if s[0].Events[0].Stage != "test" {
		t.Fatal("snapshot alias")
	}
}
func TestSteeringTraceDoesNotChangeWalk(t *testing.T) {
	m := &Model{tables: map[uint32]*flowTable{1: {indices: []uint32{0}, groups: map[uint32]*flowGroup{0: {}}, entries: map[uint32]*flowEntry{0: {destination: 65535, action: 4}}}}}
	frame := traceTestFrame()
	match := packetMatch(frame)
	plain := &flowPacket{frame: frame}
	h1, b1, e1, err1 := m.walkPacketFlowResult(1, match, nil, plain)
	if err := m.ConfigureSteeringTrace("10.137.0.212,10.137.0.214,42424"); err != nil {
		t.Fatal(err)
	}
	traced := &flowPacket{frame: frame}
	h2, b2, e2, err2 := m.walkPacketFlowResult(1, match, nil, traced)
	if h1 != h2 || b1 != b2 || e1 != e2 || err1 != err2 || !reflect.DeepEqual(plain.frame, traced.frame) {
		t.Fatal("trace changed forwarding")
	}
	if traced.trace == nil || len(traced.trace.Events) != 5 || m.activeSteeringTrace != nil {
		t.Fatal("missing events or leaked trace context")
	}
}

func TestSteeringTraceUDPRegistersAndRollingWindow(t *testing.T) {
	m := &Model{}
	if err := m.ConfigureSteeringTrace("10.137.0.212,10.137.0.214,udp:49000"); err != nil {
		t.Fatal(err)
	}
	frame := traceTestFrame()
	frame[23] = 17
	binary.BigEndian.PutUint16(frame[36:38], 49000)
	binary.BigEndian.PutUint16(frame[38:40], 8)
	for n := 0; n < len(frame); n++ {
		if _, ok := traceICMP(frame[:n], m.steeringTrace); ok {
			t.Fatal("matched truncated UDP", n)
		}
	}
	wrong := append([]byte(nil), frame...)
	wrong[37]++
	if _, ok := traceICMP(wrong, m.steeringTrace); ok {
		t.Fatal("wrong UDP port")
	}
	for n := 0; n < 12; n++ {
		binary.BigEndian.PutUint16(frame[34:36], uint16(41000+n))
		packet := &flowPacket{frame: append([]byte(nil), frame...), registerA: 17, registerB: 29}
		m.beginSteeringTrace(packet)
		var match [512]byte
		for i := 0; i < 8; i++ {
			binary.BigEndian.PutUint32(match[236-4*i:240-4*i], uint32(0x12345600+i))
		}
		packet.traceState("local_wire", 0, match, "")
	}
	s := m.packetTraceSnapshot()
	if len(s) != 8 || s[0].SourcePort != 41004 || s[7].SourcePort != 41011 || s[0].Protocol != "udp" || s[0].DestinationPort != 49000 {
		t.Fatalf("rolling trace: %+v", s)
	}
	for _, tr := range s {
		e := tr.Events[0]
		if e.RegisterA != 17 || e.RegisterB != 29 {
			t.Fatal("A/B missing")
		}
		for i, v := range e.RegistersC {
			if v != uint32(0x12345600+i) {
				t.Fatal("C register", i, v)
			}
		}
	}
}

func TestSteeringTraceARPBothDirections(t *testing.T) {
	m := &Model{}
	if err := m.ConfigureSteeringTrace("100.105.0.215,100.105.0.214,arp"); err != nil {
		t.Fatal(err)
	}
	frame := make([]byte, 42)
	binary.BigEndian.PutUint16(frame[12:14], 0x806)
	copy(frame[14:22], []byte{0, 1, 8, 0, 6, 4, 0, 1})
	copy(frame[28:32], []byte{100, 105, 0, 215})
	copy(frame[38:42], []byte{100, 105, 0, 214})
	for n := 0; n < len(frame); n++ {
		if _, ok := traceICMP(frame[:n], m.steeringTrace); ok {
			t.Fatalf("matched truncation %d", n)
		}
	}
	for _, reply := range []bool{false, true} {
		f := append([]byte(nil), frame...)
		opcode := uint16(1)
		if reply {
			opcode = 2
			copy(f[28:32], frame[38:42])
			copy(f[38:42], frame[28:32])
			binary.BigEndian.PutUint16(f[20:22], opcode)
		}
		for n := 0; n < 10; n++ {
			p := &flowPacket{frame: f, registerA: 17, registerB: 29}
			m.beginSteeringTrace(p)
			if p.trace == nil || p.trace.Protocol != "arp" || p.trace.ARPOpcode != opcode {
				t.Fatal("missing ARP trace")
			}
			var match [512]byte
			binary.BigEndian.PutUint32(match[232:236], 0x12345678)
			p.traceState("dispatch", 0, match, "")
		}
		wrong := append([]byte(nil), f...)
		wrong[41] ^= 1
		if _, ok := traceICMP(wrong, m.steeringTrace); ok {
			t.Fatal("unrelated endpoint matched")
		}
		vlan := append([]byte(nil), f[:12]...)
		vlan = append(vlan, 0x81, 0, 0, 1)
		vlan = append(vlan, f[12:]...)
		if op, ok := traceICMP(vlan, m.steeringTrace); !ok || op != opcode {
			t.Fatal("VLAN ARP missing")
		}
	}
	traces := m.packetTraceSnapshot()
	if len(traces) != 8 || traces[0].ARPOpcode != 2 || traces[7].Events[0].RegistersC[1] != 0x12345678 || traces[7].Events[0].RegisterA != 17 || traces[7].Events[0].RegisterB != 29 {
		t.Fatal("bad rolling register snapshot")
	}
	for _, offset := range []int{15, 17, 18, 19, 21} {
		bad := append([]byte(nil), frame...)
		bad[offset] = 255
		if _, ok := traceICMP(bad, m.steeringTrace); ok {
			t.Fatalf("invalid ARP field %d accepted", offset)
		}
	}
}
