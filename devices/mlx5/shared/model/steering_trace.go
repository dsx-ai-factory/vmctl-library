// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0
package model

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"net/netip"
	"strconv"
	"strings"
)

// Tracing is configured before event processing and read on the model event loop.
// Eight evaluations and 256 events each bound memory even for cyclic rule graphs.
type steeringTraceConfig struct {
	src, dst [4]byte
	id       uint16
	udp      bool
	traces   []*PacketSteeringTrace
}
type PacketSteeringTrace struct {
	Protocol        string                `json:"protocol,omitempty"`
	SourcePort      uint16                `json:"source_port,omitempty"`
	DestinationPort uint16                `json:"destination_port,omitempty"`
	ID              uint16                `json:"icmp_id"`
	Sequence        uint16                `json:"icmp_sequence"`
	Truncated       bool                  `json:"truncated"`
	Events          []PacketSteeringEvent `json:"events"`
}
type PacketSteeringEvent struct {
	Stage      string    `json:"stage"`
	Table      uint32    `json:"table"`
	Detail     string    `json:"detail,omitempty"`
	Match      string    `json:"match_hex,omitempty"`
	Header     string    `json:"header_hex,omitempty"`
	Definer    string    `json:"definer_context_hex,omitempty"`
	RegisterA  uint32    `json:"register_a"`
	RegisterB  uint32    `json:"register_b"`
	RegistersC [8]uint32 `json:"registers_c"`
	FDBRX      bool      `json:"fdb_rx"`
}

// ConfigureSteeringTrace accepts source,destination,ICMP ID or source,destination,udp:port.
// UDP retains the latest eight traces so a warm flow can be sampled. Empty disables.
func (m *Model) ConfigureSteeringTrace(filter string) error {
	if filter == "" {
		m.steeringTrace = nil
		return nil
	}
	parts := strings.Split(filter, ",")
	if len(parts) != 3 {
		return fmt.Errorf("steering_trace requires source IPv4,destination IPv4,ICMP ID")
	}
	src, e1 := netip.ParseAddr(parts[0])
	dst, e2 := netip.ParseAddr(parts[1])
	udp := strings.HasPrefix(parts[2], "udp:")
	id, e3 := strconv.ParseUint(strings.TrimPrefix(parts[2], "udp:"), 10, 16)
	if e1 != nil || e2 != nil || !src.Is4() || !dst.Is4() || e3 != nil {
		return fmt.Errorf("invalid steering_trace filter")
	}
	m.steeringTrace = &steeringTraceConfig{src: src.As4(), dst: dst.As4(), id: uint16(id), udp: udp}
	return nil
}

// Filter only complete unfragmented IPv4 ICMP, optionally inside VXLAN. Only a bounded packet prefix is retained.
func traceICMP(frame []byte, c *steeringTraceConfig) (uint16, bool) {
	for depth := 0; depth < 2; depth++ {
		if len(frame) < 14 {
			return 0, false
		}
		off := 14
		typ := binary.BigEndian.Uint16(frame[12:14])
		for typ == 0x8100 || typ == 0x88a8 {
			if len(frame) < off+4 {
				return 0, false
			}
			typ = binary.BigEndian.Uint16(frame[off+2 : off+4])
			off += 4
		}
		if typ != 0x800 || len(frame) < off+20 || frame[off]>>4 != 4 {
			return 0, false
		}
		ip := frame[off:]
		ihl := int(ip[0]&15) * 4
		total := int(binary.BigEndian.Uint16(ip[2:4]))
		if ihl < 20 || total < ihl+8 || total > len(ip) || binary.BigEndian.Uint16(ip[6:8])&0x3fff != 0 {
			return 0, false
		}
		ip = ip[:total]
		if c.udp && ip[9] == 17 && [4]byte(ip[12:16]) == c.src && [4]byte(ip[16:20]) == c.dst {
			length := int(binary.BigEndian.Uint16(ip[ihl+4 : ihl+6]))
			return binary.BigEndian.Uint16(ip[ihl : ihl+2]), length >= 8 && length <= len(ip)-ihl && binary.BigEndian.Uint16(ip[ihl+2:ihl+4]) == c.id
		}
		if !c.udp && ip[9] == 1 {
			return binary.BigEndian.Uint16(ip[ihl+6 : ihl+8]), ip[ihl] == 8 && [4]byte(ip[12:16]) == c.src && [4]byte(ip[16:20]) == c.dst && binary.BigEndian.Uint16(ip[ihl+4:ihl+6]) == c.id
		}
		if ip[9] != 17 || len(ip) < ihl+16 || binary.BigEndian.Uint16(ip[ihl+2:ihl+4]) != 4789 || ip[ihl+8]&8 == 0 {
			return 0, false
		}
		frame = ip[ihl+16:]
	}
	return 0, false
}
func (m *Model) beginSteeringTrace(packet *flowPacket) {
	c := m.steeringTrace
	if c == nil || packet == nil || packet.trace != nil || (!c.udp && len(c.traces) >= 8) {
		return
	}
	if seq, ok := traceICMP(packet.frame, c); ok {
		packet.trace = &PacketSteeringTrace{ID: c.id, Sequence: seq}
		if c.udp {
			packet.trace = &PacketSteeringTrace{Protocol: "udp", SourcePort: seq, DestinationPort: c.id}
			if len(c.traces) == 8 {
				copy(c.traces, c.traces[1:])
				c.traces = c.traces[:7]
			}
		}
		c.traces = append(c.traces, packet.trace)
	}
}
func (t *PacketSteeringTrace) add(e PacketSteeringEvent) {
	if t == nil {
		return
	}
	if len(t.Events) >= 256 {
		t.Truncated = true
		return
	}
	t.Events = append(t.Events, e)
}
func (p *flowPacket) traceState(stage string, table uint32, match [512]byte, detail string) {
	if p == nil || p.trace == nil {
		return
	}
	var registers [8]uint32
	for i := range registers {
		registers[i] = binary.BigEndian.Uint32(match[236-4*i : 240-4*i])
	}
	p.trace.add(PacketSteeringEvent{RegistersC: registers, Stage: stage, Table: table, Detail: detail, Match: hex.EncodeToString(match[:]), Header: hex.EncodeToString(p.frame[:min(128, len(p.frame))]), RegisterA: p.registerA, RegisterB: p.registerB, FDBRX: p.fdbRX})
}
func traceFlow(e *flowEntry) string {
	if e == nil {
		return "miss"
	}
	return fmt.Sprintf("action=%#x kind=%d destination=%d owner=%d reparse=%t", e.action, e.kind, e.destination, e.destinationOwner, e.reparse)
}
func (m *Model) packetTraceSnapshot() []PacketSteeringTrace {
	if m.steeringTrace == nil {
		return nil
	}
	out := make([]PacketSteeringTrace, len(m.steeringTrace.traces))
	for i, t := range m.steeringTrace.traces {
		out[i] = *t
		out[i].Events = append([]PacketSteeringEvent(nil), t.Events...)
	}
	return out
}

func (p *flowPacket) traceHit(stage string, table uint32, match [512]byte, hit *flowEntry) {
	if p != nil && p.trace != nil {
		p.traceState(stage, table, match, traceFlow(hit))
	}
}
