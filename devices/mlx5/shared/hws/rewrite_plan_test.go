// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package hws

import (
	"bytes"
	"encoding/binary"
	"errors"
	"github.com/NVIDIA/vmctl/devices/docaflow"
	"testing"
)

func TestSharedRewritePlanTransactionalAndReusable(t *testing.T) {
	ops := [][8]byte{{0x10, 4, 0, 0}, {0x10, 5, 0, 16}}
	plan, err := CompileRewrite(ops)
	if err != nil {
		t.Fatal(err)
	}
	args := make([]byte, 16)
	binary.BigEndian.PutUint32(args[4:], 0x02030405)
	binary.BigEndian.PutUint32(args[12:], 0x0607)
	original := make([]byte, 14)
	for _, owned := range []bool{false, true} {
		frame := bytes.Clone(original)
		var match [512]byte
		got, err := plan.Apply(frame, owned, args, &match)
		if err != nil || !bytes.Equal(got[:6], []byte{2, 3, 4, 5, 6, 7}) {
			t.Fatalf("rewrite: %x %v", got, err)
		}
		if !owned && !bytes.Equal(frame, original) {
			t.Fatal("borrowed frame modified")
		}
		if get(match[:], "fte_match_set_lyr_2_4", "dmac_47_16") != 0x02030405 {
			t.Fatal("parsed match not updated")
		}
		// Reusing a cached plan must observe new argument bytes, not stale operands.
		binary.BigEndian.PutUint32(args[12:], 0x0809)
		got, err = plan.Apply(original, false, args, &match)
		if err != nil || !bytes.Equal(got[4:6], []byte{8, 9}) {
			t.Fatal("cached arguments")
		}
		binary.BigEndian.PutUint32(args[12:], 0x0607)
	}
	bad, err := CompileRewrite([][8]byte{{0x10, 4, 0, 0}, {0x10, 8, 0, 16}})
	if err != nil {
		t.Fatal(err)
	}
	for _, owned := range []bool{false, true} {
		frame := bytes.Clone(original)
		var match [512]byte
		before := match
		if _, err := bad.Apply(frame, owned, args, &match); !errors.Is(err, docaflow.ErrInvalidPacket) {
			t.Fatalf("lost packet diagnostic: %v", err)
		}
		if !bytes.Equal(frame, original) || match != before {
			t.Fatal("failed rewrite partially committed")
		}
		if _, err := plan.Apply(frame, owned, args[:7], &match); err == nil {
			t.Fatal("truncated arguments accepted")
		}
	}
	for _, op := range [][8]byte{{0xff}, {0x44, 7, 0, 2}, {0x10, 3, 0, 16}} {
		if _, err := CompileRewrite([][8]byte{op}); err == nil {
			t.Fatalf("unsupported operation accepted: %x", op)
		}
	}
}
