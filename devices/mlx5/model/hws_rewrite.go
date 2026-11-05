// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package model

import (
	"encoding/binary"
	"fmt"

	"github.com/nvidia-dev/vmctl/devices/docaflow"
	"github.com/nvidia-dev/vmctl/internal/diagnostic"
)

// Inline STC SET uses a template operand, while STE DW7 supplies the rule's
// actual value (including zero). Normalize only packet fields supported by the
// shared executor; metadata and structural EtherType edits keep their paths.
func inlinePacketSet(param []byte) ([8]byte, bool) {
	var op [8]byte
	copy(op[:4], param[:4])
	field := binary.BigEndian.Uint16(op[:2]) & 0xfff
	return op, op[0]>>4 == 1 && (packetSetField(field) || field == 0x15 || field == 0x16) && validPatternOp(op) && allZero(param[8:])
}

// Route newly supported MAC, TTL, and port edits to the shared executor. Existing
// structural and metadata sequences retain their original packet-path behavior.
func patternHasRewriteActions(ops [][8]byte) bool {
	for _, op := range ops {
		if (op[0]>>4 == 1 || op[0]>>4 == 2) && packetSetField(binary.BigEndian.Uint16(op[:2])&0xfff) {
			return !patternHasMetadataCopy(ops) && !patternHasReverseCopyBack(ops) &&
				!patternHasReverseSave(ops) && !patternHasCopyBack(ops) &&
				!patternHasProtocolCopy(ops) && !patternHasStructure(ops)
		}
	}
	return false
}

// Compilation runs when the immutable pattern is installed. Direct model test
// fixtures may initialize lazily; both commands and packet work belong to the
// same serialized model event loop.
type rewriteOperation struct {
	opcode, shift, sourceShift, length uint8
	sourceRegister, targetRegister     int
	sourceField, targetField           docaflow.Field
	mask                               uint32
	match                              wireField
}
type rewritePlan struct{ operations []rewriteOperation }

func (leaf *hwsLeaf) prepareRewrite() bool {
	if leaf.rewriteReady {
		return leaf.rewrite != nil
	}
	leaf.rewriteReady = true
	if !patternHasRewriteActions(leaf.pattern) {
		return false
	}
	plan := &rewritePlan{operations: make([]rewriteOperation, len(leaf.pattern))}
	for i, a := range leaf.pattern {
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
		op.sourceField = patternPacketFields[id].field
		if op.opcode == 3 {
			id = binary.BigEndian.Uint16(a[4:6])
			op.shift = a[6]
		}
		op.targetRegister = patternRegister(id)
		if op.targetRegister >= 0 {
			continue
		}
		mapping := patternPacketFields[id]
		op.targetField = mapping.field
		switch id {
		case 0x15:
			op.match = wireField{44 * 8, 32}
		case 0x16:
			op.match = wireField{60 * 8, 32}
		default:
			op.match = field("fte_match_set_lyr_2_4", mapping.match)
		}
	}
	leaf.rewrite = plan
	return true
}

func (p *flowPacket) applyRewritePattern(edit *patternEdit, match *[512]byte) error {
	if !edit.pattern.prepareRewrite() {
		return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "mlx5 pattern is not a packet rewrite"}
	}
	ops := edit.pattern.rewrite.operations
	start := uint64(edit.offset)
	end := start + uint64(len(ops))*8
	if end > uint64(len(edit.argument.argData)) {
		return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "mlx5 pattern arguments are out of bounds", Fields: []diagnostic.Field{{Label: "argument offset", Value: fmt.Sprint(start)}, {Label: "required bytes", Value: fmt.Sprint(len(ops) * 8)}, {Label: "available bytes", Value: fmt.Sprint(len(edit.argument.argData))}}}
	}
	// ARG writes and packet execution are serialized in the model event loop.
	// No external callbacks occur during the transaction; a borrowed slice is a
	// stable operand snapshot until commit, avoiding a per-packet allocation.
	args := edit.argument.argData[start:end]
	editor := docaflow.Begin(p.frame)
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
					return err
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
		updated, err := editor.Edit(docaflow.Action{Operation: operation, Field: op.targetField, Offset: op.shift, Length: op.length, Value: value})
		if err != nil {
			return err
		}
		setField(next[:], op.match, uint64(updated))
	}
	if p.owned {
		p.frame = editor.CommitOwned()
	} else {
		p.frame = editor.Bytes()
	}
	p.owned = true
	*match = next
	return nil
}

// PRM decoding and parsed-match offsets belong to the mlx5 model. The
// shared executor sees only logical header fields and never firmware IDs.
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
	0x15:  {docaflow.IPv4Source, ""},
	0x16:  {docaflow.IPv4Destination, ""},
	0x11d: {docaflow.IPv4TotalLength, ""},
	0x4a:  {docaflow.IPv4Protocol, ""},
	6:     {docaflow.IPv4DSCP, ""},
	0x73:  {docaflow.IPv4ECN, ""},
}

// Field numbers from mlx5 PRM / DPDK mlx5_prm.h. This intentionally excludes
// structural fields, inner headers, and protocol conversion.
func packetSetField(field uint16) bool {
	switch field {
	case 1, 2, 4, 5, 8, 9, 0xa, 0xb, 0xc:
		return true
	}
	return false
}
