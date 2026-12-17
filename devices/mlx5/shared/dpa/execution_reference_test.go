// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestReservedCompressedEncoding(t *testing.T) {
	// RV64C reserves this arithmetic subencoding. Unicorn2.1.4 retires it
	// as a no-op, so it is excluded from valid-instruction differential tests.
	if _, ok := expandCompressed(0x9efd); ok {
		t.Fatal("reserved compressed instruction accepted")
	}
}

func TestCompressedExecutionReference(t *testing.T) {
	root := os.Getenv("VMCTL_PUBLIC_PCC_FIXTURES")
	if root == "" {
		t.Skip("offline reference directory not supplied")
	}
	raw, err := os.ReadFile(filepath.Join(root, "execution/compressed-reference.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Instruction   uint16
		Before, After [32]uint64
		PC            uint64
		MemorySHA256  string `json:"memory_sha256"`
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) != 2048 {
		t.Fatal("incomplete reference corpus", len(cases))
	}
	initial := make([]byte, 65536)
	for i := range initial {
		initial[i] = byte(i*17 + 3)
	}
	for i, c := range cases {
		s := space(t, 65536+4096, 2)
		code := make([]byte, 4096)
		binary.LittleEndian.PutUint16(code, c.Instruction)
		if err := s.Map(0x1000, 4096, Readable|Executable, code); err != nil {
			t.Fatal(err)
		}
		if err := s.Map(0x10000, 65536, Readable|Writable, initial); err != nil {
			t.Fatal(err)
		}
		state := Thread{X: c.Before, PC: 0x1000}
		if err := state.step(s); err != nil {
			t.Fatalf("case%d ins%04x: %v", i, c.Instruction, err)
		}
		if state.PC != c.PC || state.X != c.After {
			t.Fatalf("case%d ins%04x: pc=%#x want%#x registers=%#v want%#v", i, c.Instruction, state.PC, c.PC, state.X, c.After)
		}
		got := make([]byte, 65536)
		if err := s.Read(0x10000, got); err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(got)
		if hex.EncodeToString(sum[:]) != c.MemorySHA256 {
			t.Fatalf("case%d ins%04x: memory mismatch", i, c.Instruction)
		}
		s.Close()
	}
}
