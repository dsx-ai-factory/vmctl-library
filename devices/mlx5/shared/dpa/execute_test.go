// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import (
	"context"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIntegerProgram(t *testing.T) {
	raw, err := os.ReadFile("testdata/integer.hex")
	if err != nil {
		t.Fatal(err)
	}
	code, err := hex.DecodeString(strings.TrimSpace(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	p, err := NewProcesses(1, 3, 4096, 4096)
	if err != nil {
		t.Fatal(err)
	}
	id, err := p.Create(7)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Map(7, id, 0x1000, uint64(len(code)), Readable|Executable, code); err != nil {
		t.Fatal(err)
	}
	if err := p.Map(7, id, 0x2000, 64, Readable|Writable, nil); err != nil {
		t.Fatal(err)
	}
	thread := Thread{PC: 0x1000}
	thread.X[12] = 0x2000
	err = p.Run(context.Background(), 7, id, &thread, 100)
	var trap *Trap
	if !errors.As(err, &trap) || trap.Cause != "breakpoint" || thread.PC != 0x1028 {
		t.Fatalf("state%+v error%v", thread, err)
	}
	for reg, want := range map[int]uint64{0: 0, 10: 0, 11: 15, 13: 0, 14: 255, 15: ^uint64(0), 16: 0, 17: 0} {
		if thread.X[reg] != want {
			t.Fatalf("x%d=%#x want%#x", reg, thread.X[reg], want)
		}
	}
	var value [8]byte
	if err := p.Read(7, id, 0x2000, value[:]); err != nil || binary.LittleEndian.Uint64(value[:]) != 15 {
		t.Fatal(err, value)
	}
}

func TestExecutionFencesAndFaults(t *testing.T) {
	p := processes(t)
	id, err := p.Create(1)
	if err != nil {
		t.Fatal(err)
	}
	// JAL zero,0 loops forever unless the execution slice is bounded.
	if err := p.Map(1, id, 0, 4, Readable|Executable, []byte{0x6f, 0, 0, 0}); err != nil {
		t.Fatal(err)
	}
	state := Thread{}
	if err := p.Run(context.Background(), 2, id, &state, 10); err != ErrPermission || state.Retired != 0 {
		t.Fatal(err, state)
	}
	if err := p.Run(context.Background(), 1, id, &state, 10); err != nil || state.Retired != 10 || state.PC != 0 {
		t.Fatal(err, state)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := p.Run(ctx, 1, id, &state, 10); err != context.Canceled || state.Retired != 10 {
		t.Fatal(err, state)
	}
	p.Reset()
	if err := p.Run(context.Background(), 1, id, &state, 10); err != ErrPermission {
		t.Fatal(err)
	}
	s := space(t, 32, 3)
	// LD a0,0(a1), followed by an unsupported custom instruction.
	if err := s.Map(0, 8, Executable, []byte{3, 0xb5, 5, 0, 0x0b, 0, 0, 0}); err != nil {
		t.Fatal(err)
	}
	state = Thread{}
	state.X[10] = 123
	state.X[11] = 0x100
	err = state.step(s)
	var trap *Trap
	if !errors.As(err, &trap) || trap.Cause != "load access" || state.PC != 0 || state.X[10] != 123 || state.Retired != 0 {
		t.Fatal(err, state)
	}
	state.PC = 4
	if err = state.step(s); !errors.As(err, &trap) || trap.Cause != "unsupported instruction" || state.PC != 4 {
		t.Fatal(err, state)
	}
}

func TestPublicSPCXContextSaveExecution(t *testing.T) {
	root := os.Getenv("VMCTL_PUBLIC_PCC_FIXTURES")
	if root == "" {
		t.Skip("public SDK fixture directory not supplied")
	}
	files, err := filepath.Glob(filepath.Join(root, "spcx-device-*.elf"))
	if err != nil || len(files) != 4 {
		t.Fatal(files, err)
	}
	libs := make(map[string][]byte)
	for _, name := range []string{"libflexio-al.so", "libflexio-al-cp.so"} {
		libs[name], err = os.ReadFile(filepath.Join(root, "sdk/opt/mellanox/flexio/lib/cx9", name))
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range files {
		t.Run(filepath.Base(name), func(t *testing.T) {
			raw, err := os.ReadFile(name)
			if err != nil {
				t.Fatal(err)
			}
			p, err := NewProcesses(1, 16, 1<<20, 1<<20)
			if err != nil {
				t.Fatal(err)
			}
			id, entry, err := p.CreateImage(1, raw, libs)
			if err != nil {
				t.Fatal(err)
			}
			// ELF entry is the device's context-save routine. Supply its actual writable
			// context argument and a breakpoint return trampoline; this is not PCC init.
			if err := p.Map(1, id, 0x90000000, 4, Executable, []byte{0x73, 0, 0x10, 0}); err != nil {
				t.Fatal(err)
			}
			if err := p.Map(1, id, 0x91000000, 128, Readable|Writable, nil); err != nil {
				t.Fatal(err)
			}
			state := Thread{PC: entry}
			for n := 1; n < 32; n++ {
				state.X[n] = uint64(n) * 0x111111111111111
			}
			state.X[1] = 0x90000000
			state.X[10] = 0x91000000
			before := state
			err = p.Run(context.Background(), 1, id, &state, 32)
			var trap *Trap
			if !errors.As(err, &trap) || trap.Cause != "breakpoint" || state.PC != 0x90000000 || state.X[10] != 0 {
				t.Fatal(err, state)
			}
			var contextBytes [128]byte
			if err := p.Read(1, id, 0x91000000, contextBytes[:]); err != nil {
				t.Fatal(err)
			}
			registers := []int{3, 0, 1, 2, 8, 9, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27}
			for i, reg := range registers {
				if reg == 0 {
					continue
				}
				got := binary.LittleEndian.Uint64(contextBytes[i*8:])
				if got != before.X[reg] {
					t.Fatalf("saved x%d=%#x want%#x", reg, got, before.X[reg])
				}
			}
			if state.Retired != 17 {
				t.Fatalf("retired%d instructions, want17", state.Retired)
			}
			p.Reset()
		})
	}
}
