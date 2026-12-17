// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package hws

import (
	"encoding/binary"
	"fmt"
	"github.com/NVIDIA/vmctl/devices/docaflow"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/protocol"
)

type rewriteOperation struct {
	opcode, shift, sourceShift, length uint8
	sourceRegister, targetRegister     int
	sourceField, targetField           docaflow.Field
	mask                               uint32
	match                              protocol.Field
}
type RewritePlan struct{ operations []rewriteOperation }

// CompileRewrite compiles immutable mlx5 descriptors once for cached execution.
func CompileRewrite(ops [][8]byte) (*RewritePlan, error) {
	plan := &RewritePlan{operations: make([]rewriteOperation, len(ops))}
	if err := plan.decode(ops); err != nil {
		return nil, err
	}
	return plan, nil
}
func (plan *RewritePlan) decode(ops [][8]byte) error {
	for i, a := range ops {
		if !validPatternOp(a) || (a[0]>>4 != 1 && a[0]>>4 != 2 && a[0]>>4 != 3 && a[0]>>4 != 6) {
			return fmt.Errorf("invalid mlx5 rewrite operation %d", i)
		}
		op := &plan.operations[i]
		op.opcode, op.shift, op.sourceShift, op.length = a[0]>>4, a[2], a[2], a[3]
		if op.opcode == 6 {
			continue
		}
		if op.length == 0 {
			op.length = 32
		}
		op.mask = uint32(0xffffffff) >> (32 - op.length)
		id := binary.BigEndian.Uint16(a[:2]) & 0xfff
		op.sourceRegister = patternRegister(id)
		source, sourceOK := patternPacketFields[id]
		op.sourceField = source.field
		if op.opcode == 3 && op.sourceRegister < 0 && !sourceOK {
			return fmt.Errorf("unsupported mlx5 rewrite source %x", id)
		}
		if op.opcode == 3 {
			id = binary.BigEndian.Uint16(a[4:6])
			op.shift = a[6]
		}
		op.targetRegister = patternRegister(id)
		if op.targetRegister >= 0 {
			continue
		}
		mapping, ok := patternPacketFields[id]
		if !ok {
			return fmt.Errorf("unsupported mlx5 rewrite target %x", id)
		}
		op.targetField = mapping.field
		switch id {
		case 0x15:
			op.match = protocol.Field{Offset: 44 * 8, Width: 32}
		case 0x16:
			op.match = protocol.Field{Offset: 60 * 8, Width: 32}
		case 0x17:
			// TCI is split across VID, CFI and priority in parsed match state.
		default:
			op.match = field("fte_match_set_lyr_2_4", mapping.match)
		}
	}
	return nil
}

// Apply updates the packet and parsed-match state atomically. The argument bytes
// must remain stable during the call; no argument or packet buffer is retained.
func (plan *RewritePlan) Apply(frame []byte, owned bool, args []byte, match *[512]byte) ([]byte, error) {
	ops := plan.operations
	if len(args)/8 < len(ops) {
		return nil, fmt.Errorf("mlx5 rewrite arguments are out of bounds")
	}
	editor := docaflow.Begin(frame)
	next := *match
	for i, op := range ops {
		if op.opcode == 6 {
			continue
		}
		var value uint32
		if op.opcode == 1 || op.opcode == 2 {
			value = binary.BigEndian.Uint32(args[i*8+4:i*8+8]) & op.mask
		} else {
			if op.sourceRegister >= 0 {
				value = binary.BigEndian.Uint32(next[op.sourceRegister:])
			} else {
				var err error
				value, err = editor.Read(op.sourceField)
				if err != nil {
					return nil, err
				}
			}
			value = (value >> op.sourceShift) & op.mask
		}
		if op.targetRegister >= 0 {
			old := binary.BigEndian.Uint32(next[op.targetRegister:])
			binary.BigEndian.PutUint32(next[op.targetRegister:], old & ^(op.mask<<op.shift) | value<<op.shift)
			continue
		}
		operation := docaflow.Set
		if op.opcode == 2 {
			operation = docaflow.Add
		}
		targetField, parsedField := op.targetField, op.match
		// Captured DOCA CT NAT patterns address the shared L4 port locations
		// using UDP field IDs even for TCP. Keep the logical executor typed
		// and update the parsed transport fields for the actual protocol.
		if getField(next[:], parserL2IpProtocol) == 6 {
			switch targetField {
			case docaflow.UDPSourcePort:
				targetField, parsedField = docaflow.TCPSourcePort, parserL2TcpSport
			case docaflow.UDPDestinationPort:
				targetField, parsedField = docaflow.TCPDestinationPort, parserL2TcpDport
			}
		}
		updated, err := editor.Edit(docaflow.Action{Operation: operation, Field: targetField, Offset: op.shift, Length: op.length, Value: value})
		if err != nil {
			return nil, err
		}
		if op.targetField == docaflow.OuterVLANTCI {
			setField(next[:], parserL2FirstVid, uint64(updated&0xfff))
			setField(next[:], parserL2FirstCfi, uint64(updated>>12&1))
			setField(next[:], parserL2FirstPrio, uint64(updated>>13&7))
		} else {
			setField(next[:], parsedField, uint64(updated))
		}
	}
	if owned {
		frame = editor.CommitOwned()
	} else {
		frame = editor.Bytes()
	}
	*match = next
	return frame, nil
}

var patternPacketFields = map[uint16]struct {
	field docaflow.Field
	match string
}{
	1:     {docaflow.SourceMACUpper, "smac_47_16"},
	2:     {docaflow.SourceMACLower, "smac_15_0"},
	4:     {docaflow.DestinationMACUpper, "dmac_47_16"},
	5:     {docaflow.DestinationMACLower, "dmac_15_0"},
	8:     {docaflow.TCPSourcePort, "tcp_sport"},
	9:     {docaflow.TCPDestinationPort, "tcp_dport"},
	0xb:   {docaflow.UDPSourcePort, "udp_sport"},
	0xc:   {docaflow.UDPDestinationPort, "udp_dport"},
	0xa:   {docaflow.IPv4TTL, "ttl_hoplimit"},
	0x17:  {docaflow.OuterVLANTCI, ""},
	0x15:  {docaflow.IPv4Source, ""},
	0x16:  {docaflow.IPv4Destination, ""},
	0x11d: {docaflow.IPv4TotalLength, ""},
	0x4a:  {docaflow.IPv4Protocol, ""},
	6:     {docaflow.IPv4DSCP, "ip_dscp"},
	0x73:  {docaflow.IPv4ECN, ""},
}
