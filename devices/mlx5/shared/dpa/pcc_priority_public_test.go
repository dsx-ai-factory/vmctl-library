// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import (
	"bytes"
	"context"
	"debug/elf"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestPublicPCCPrioritySetter(t *testing.T) {
	root := os.Getenv("VMCTL_PUBLIC_PCC_FIXTURES")
	if root == "" {
		t.Skip("public SDK fixture directory not supplied")
	}
	raw, err := os.ReadFile(filepath.Join(root, "spcx-device-7f588.elf"))
	if err != nil {
		t.Fatal(err)
	}
	f, err := elf.NewFile(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	syms, err := f.Symbols()
	if err != nil {
		t.Fatal(err)
	}
	symbols := map[string]uint64{}
	for _, s := range syms {
		symbols[s.Name] = s.Value
	}
	libs := map[string][]byte{}
	for _, name := range []string{"libflexio-al.so", "libflexio-al-cp.so"} {
		libs[name], err = os.ReadFile(filepath.Join(root, "sdk/opt/mellanox/flexio/lib/cx9", name))
		if err != nil {
			t.Fatal(err)
		}
	}
	p, err := NewProcesses(1, 32, 4<<20, 4<<20)
	if err != nil {
		t.Fatal(err)
	}
	id, _, err := p.CreateImage(7, raw, libs)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Reset()
	for _, m := range []struct {
		base, size uint64
		permission Permission
		data       []byte
	}{
		{0x90000000, 4, Executable, []byte{0x73, 0, 0x10, 0}},
		{0x91000000, 65536, Readable | Writable, nil},
		{0x95000000, 4096, Readable | Writable, nil},
	} {
		if err := p.Map(7, id, m.base, m.size, m.permission, m.data); err != nil {
			t.Fatal(err)
		}
	}
	write := func(address uint64, data []byte) {
		t.Helper()
		if err := p.Write(7, id, address, data); err != nil {
			t.Fatal(err)
		}
	}
	contextData := make([]byte, 4096)
	binary.LittleEndian.PutUint64(contextData[0x20:], 0x95000100)
	binary.LittleEndian.PutUint64(contextData[0x138:], 0x95000200) // Rank-zero TLS.
	binary.BigEndian.PutUint32(contextData[0x304:], 2<<16)
	binary.BigEndian.PutUint32(contextData[0x30c:], 3)
	binary.BigEndian.PutUint32(contextData[0x310:], 0x2001)
	write(0x95000000, contextData)
	if symbols["init_done"] == 0 || symbols["priv_doca_pcc_dev_probe_prio_set"] == 0 {
		t.Fatal("public symbols missing")
	}
	// Fixture initialization of the public port-zero E2E flag, at the offset
	// used by this pinned public setter. This is not host-startup verification.
	write(symbols["init_done"]+0x9c, []byte{1, 0, 0, 0})
	if err := p.ProvisionPCCTableForApplication(7, id, 2, 2); err != nil {
		t.Fatal(err)
	}
	var updates []PCCProbePriority
	fail := false
	if err := p.ProvisionPCCPriorityQueues(7, id, 1, func(update PCCProbePriority) error {
		if fail {
			return ErrPermission
		}
		updates = append(updates, update)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := p.SetPCCFlowHint(7, id, 0x2001, 23, 10); err != nil {
		t.Fatal(err)
	}
	call := func(enable, dscp uint64) uint64 {
		t.Helper()
		state := Thread{PC: symbols["priv_doca_pcc_dev_probe_prio_set"]}
		state.X[1], state.X[2], state.X[4] = 0x90000000, 0x9100fff0, 0x95000000
		state.X[11], state.X[12], state.X[13], state.X[14] = 0x95000300, enable, dscp, 1
		err := p.Run(context.Background(), 7, id, &state, 100000)
		var trap *Trap
		if !errors.As(err, &trap) || trap.Cause != "breakpoint" || state.PC != 0x90000000 {
			t.Fatalf("public setter pc=%#x err=%v", state.PC, err)
		}
		return state.X[10]
	}
	for _, dscp := range []uint64{0, 1, 10, 48, 63} {
		if result := call(1, dscp); result != 0 {
			t.Fatal("public setter rejected", dscp, result)
		}
		if got := updates[len(updates)-1]; got != (PCCProbePriority{23, true, byte(dscp)}) {
			t.Fatal(got)
		}
	}
	if result := call(0, 48); result != 0 || updates[len(updates)-1] != (PCCProbePriority{23, false, 0}) {
		t.Fatal("disable", result, updates)
	}
	fail = true
	if result := call(1, 48); result != 1 || len(updates) != 6 {
		t.Fatal("failed update acknowledged", result, updates)
	}
}
