// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package eswitch

import (
	"encoding/binary"
	"testing"
)

// Regression: the stock driver's flow-control query (PFCC, register 0x5007)
// fell through to the unimplemented default and got BAD_OP on every DPU boot.
func TestPFCCReportsDefaultGlobalPause(t *testing.T) {
	m, _ := newTestModel(t)
	m.initialized = true
	in, out := make([]byte, 16+32), make([]byte, 16+32)
	set(in[16:], "pfcc_reg", "local_port", 1)
	m.portRegister(0x5007, false, in, out)
	if out[0] != 0 {
		t.Fatalf("query: status %x", out[0])
	}
	for name, want := range map[string]uint64{"local_port": 1, "aptx": 1, "aprx": 1, "pptx": 1, "pprx": 1, "pfctx": 0, "pfcrx": 0} {
		if got := get(out[16:], "pfcc_reg", name); got != want {
			t.Fatalf("%s = %d, want %d: %x", name, got, want, out)
		}
	}
}

func TestPFCCWritesPauseAndPFC(t *testing.T) {
	m, _ := newTestModel(t)
	m.initialized = true
	in, out := make([]byte, 16+32), make([]byte, 16+32)
	set(in[16:], "pfcc_reg", "local_port", 1)
	set(in[16:], "pfcc_reg", "pfctx", 0x08)
	set(in[16:], "pfcc_reg", "pfcrx", 0x08)
	m.portRegister(0x5007, true, in, out) // pptx/pprx 0: global pause off.
	if out[0] != 0 {
		t.Fatalf("write: status %x", out[0])
	}
	clear(out)
	m.portRegister(0x5007, false, in, out)
	if get(out[16:], "pfcc_reg", "pptx") != 0 || get(out[16:], "pfcc_reg", "pprx") != 0 ||
		get(out[16:], "pfcc_reg", "pfctx") != 0x08 || get(out[16:], "pfcc_reg", "pfcrx") != 0x08 {
		t.Fatalf("after write: %x", out)
	}
	// A masked pause field is left unchanged.
	clear(in[16:])
	set(in[16:], "pfcc_reg", "local_port", 1)
	set(in[16:], "pfcc_reg", "pptx", 1)
	set(in[16:], "pfcc_reg", "pprx_mask_n", 1)
	clear(out)
	m.portRegister(0x5007, true, in, out)
	if get(out[16:], "pfcc_reg", "pptx") != 1 || get(out[16:], "pfcc_reg", "pprx") != 0 {
		t.Fatalf("masked write: %x", out)
	}
}

func TestPFCCRejectsOtherPorts(t *testing.T) {
	m, _ := newTestModel(t)
	m.initialized = true
	in, out := make([]byte, 16+32), make([]byte, 16+32)
	set(in[16:], "pfcc_reg", "local_port", 2)
	m.portRegister(0x5007, false, in, out)
	if out[0] != 3 {
		t.Fatalf("port 2: status %x, want 3", out[0])
	}
}

// The driver's exact path: ACCESS_REG (0x805) query of register 0x5007.
func TestPFCCViaAccessRegisterDispatch(t *testing.T) {
	m, _ := newTestModel(t)
	m.enabled, m.initialized = true, true
	in := make([]byte, 16+32)
	binary.BigEndian.PutUint16(in[6:8], 1) // op_mod: query (read).
	binary.BigEndian.PutUint16(in[10:12], 0x5007)
	set(in[16:], "pfcc_reg", "local_port", 1)
	out := firmware(t, m, 0x805, in, 16+32)
	if out[0] != 0 || get(out[16:], "pfcc_reg", "pptx") != 1 {
		t.Fatalf("ACCESS_REG PFCC query: %x", out)
	}
}
