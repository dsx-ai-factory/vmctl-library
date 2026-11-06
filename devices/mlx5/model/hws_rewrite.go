// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package model

import (
	"encoding/binary"
	"fmt"

	"github.com/nvidia-dev/vmctl/devices/mlx5/shared/hws"
	"github.com/nvidia-dev/vmctl/internal/diagnostic"
)

// Inline STC SET uses a template operand, while STE DW7 supplies the rule's
// actual value (including zero). Normalize only packet fields supported by the
// shared executor; metadata and structural EtherType edits keep their paths.
func inlinePacketSet(param []byte) ([8]byte, bool) {
	return hws.InlinePacketSet(param)
}

// Route newly supported MAC, TTL, and port edits to the shared executor. Existing
// structural and metadata sequences retain their original packet-path behavior.
func patternHasRewriteActions(ops [][8]byte) bool {
	for _, op := range ops {
		if (op[0]>>4 == 1 || op[0]>>4 == 2) && hws.PacketSetField(binary.BigEndian.Uint16(op[:2])&0xfff) {
			return !patternHasMetadataCopy(ops) && !patternHasReverseCopyBack(ops) &&
				!patternHasReverseSave(ops) && !patternHasCopyBack(ops) &&
				!patternHasProtocolCopy(ops) && !patternHasStructure(ops)
		}
	}
	return false
}

type rewritePlan = hws.RewritePlan

func (leaf *hwsLeaf) prepareRewrite() bool {
	if leaf.rewriteReady {
		return leaf.rewrite != nil
	}
	leaf.rewriteReady = true
	if !patternHasRewriteActions(leaf.pattern) {
		return false
	}
	plan, err := hws.CompileRewrite(leaf.pattern)
	if err != nil {
		return false
	}
	leaf.rewrite = plan
	return true
}

func (p *flowPacket) applyRewritePattern(edit *patternEdit, match *[512]byte) error {
	if !edit.pattern.prepareRewrite() {
		return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "mlx5 pattern is not a packet rewrite"}
	}
	count := len(edit.pattern.pattern)
	start := uint64(edit.offset)
	end := start + uint64(count)*8
	if end > uint64(len(edit.argument.argData)) {
		return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "mlx5 pattern arguments are out of bounds", Fields: []diagnostic.Field{{Label: "argument offset", Value: fmt.Sprint(start)}, {Label: "required bytes", Value: fmt.Sprint(count * 8)}, {Label: "available bytes", Value: fmt.Sprint(len(edit.argument.argData))}}}
	}
	// ARG writes and packet execution are serialized in the model event loop.
	// No external callbacks occur during the transaction; a borrowed slice is a
	// stable operand snapshot until commit, avoiding a per-packet allocation.
	args := edit.argument.argData[start:end]
	frame, err := edit.pattern.rewrite.Apply(p.frame, p.owned, args, match)
	if err != nil {
		return err
	}
	p.frame, p.owned = frame, true
	return nil
}

func packetSetField(f uint16) bool { return hws.PacketSetField(f) }
