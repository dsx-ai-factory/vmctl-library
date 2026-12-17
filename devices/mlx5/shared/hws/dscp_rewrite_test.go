// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package hws

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestCapturedInlineDSCPRewrite(t *testing.T) {
	// Captured MODIFY_STC SET OUT_IP_DSCP, length6. STE supplies the value.
	var ctx [128]byte
	ctx[7], ctx[18], ctx[19] = 1, 6, 6
	copy(ctx[32:], []byte{0x10, 6, 0, 6, 0, 0, 0, 0x3f})
	if _, err := DecodeSTC(0xc, ctx[:]); err != nil {
		t.Fatal(err)
	}
	op, ok := InlinePacketSet(ctx[32:48])
	if !ok {
		t.Fatal("captured DSCP SET rejected")
	}
	plan, err := CompileRewrite([][8]byte{op})
	if err != nil {
		t.Fatal(err)
	}
	for _, owned := range []bool{false, true} {
		for ecn := byte(0); ecn < 4; ecn++ {
			frame := make([]byte, 54)
			binary.BigEndian.PutUint16(frame[12:], 0x800)
			frame[14], frame[15], frame[22], frame[23], frame[46] = 0x45, 0xa8|ecn, 64, 6, 0x50
			binary.BigEndian.PutUint16(frame[16:], 40)
			binary.BigEndian.PutUint16(frame[24:], 0x1234)
			binary.BigEndian.PutUint16(frame[50:], 0x5678)
			original := bytes.Clone(frame)
			var match [512]byte
			set(match[:], "fte_match_set_lyr_2_4", "ip_dscp", 42)
			set(match[:], "fte_match_set_lyr_2_4", "ip_ecn", uint64(ecn))
			for _, value := range []byte{2, 0, 63} {
				args := make([]byte, 8)
				args[7] = value
				got, err := plan.Apply(frame, owned, args, &match)
				if err != nil {
					t.Fatal(err)
				}
				want := bytes.Clone(original)
				want[15] = value<<2 | ecn
				binary.BigEndian.PutUint16(want[24:], checksumDelta(0x1234, uint32(original[15]), uint32(want[15])))
				if !bytes.Equal(got, want) {
					t.Fatalf("DSCP %d ECN %d got %x want %x", value, ecn, got, want)
				}
				if get(match[:], "fte_match_set_lyr_2_4", "ip_dscp") != uint64(value) || get(match[:], "fte_match_set_lyr_2_4", "ip_ecn") != uint64(ecn) {
					t.Fatal("parsed DSCP/ECN mismatch")
				}
				if !owned && !bytes.Equal(frame, original) {
					t.Fatal("borrowed source mutated")
				}
				// Restore the input to exercise fresh runtime operands for the same plan.
				copy(frame, original)
			}
		}
	}
}

func TestDSCPSetBoundsAndCopyCompatibility(t *testing.T) {
	for _, op := range [][8]byte{{0x10, 6, 0, 7}, {0x10, 6, 1, 6}, {0x10, 6, 0, 0}} {
		if validPatternOp(op) {
			t.Fatalf("out of bounds accepted %x", op)
		}
	}
	// DSCP-to-metadata COPY was already supported and must remain valid.
	if !validPatternOp([8]byte{0x30, 6, 0, 6, 0, 0x56, 0, 0}) {
		t.Fatal("existing DSCP COPY rejected")
	}
}
