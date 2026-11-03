// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"bytes"
	"encoding/binary"
	"testing"
)

// MFT reaches NV configuration through ACCESS_REG when it cannot use the ICMD
// gateway, for example from DPF's DPU agent. Without the hook the model
// answered MNVDA with BAD_OP and mlxconfig failed to query the DPU.
func TestAccessRegisterRoutesManagementRegisters(t *testing.T) {
	m, _ := newTestModel(t)
	m.enabled, m.initialized = true, true
	var gotReg uint16
	var gotWrite bool
	m.RegisterAccess = func(reg uint16, write bool, data []byte) (byte, bool) {
		if reg != 0x9024 {
			return 0, false
		}
		gotReg, gotWrite = reg, write
		copy(data[12:], "answer")
		return 0, true
	}
	in := make([]byte, 16+268)
	binary.BigEndian.PutUint16(in[6:8], 1) // op_mod: query (read)
	binary.BigEndian.PutUint16(in[10:12], 0x9024)
	out := firmware(t, m, 0x805, in, len(in))
	if out[0] != 0 || gotReg != 0x9024 || gotWrite {
		t.Fatalf("MNVDA query: status %#x, reg %#x, write %v", out[0], gotReg, gotWrite)
	}
	if !bytes.Equal(out[16+12:16+18], []byte("answer")) {
		t.Fatalf("MNVDA reply not returned: %x", out[16:40])
	}
}

func TestAccessRegisterReportsTheAuthorityStatus(t *testing.T) {
	m, _ := newTestModel(t)
	m.enabled, m.initialized = true, true
	m.RegisterAccess = func(uint16, bool, []byte) (byte, bool) { return 0x3, true }
	in := make([]byte, 16+160)
	binary.BigEndian.PutUint16(in[6:8], 1)
	binary.BigEndian.PutUint16(in[10:12], 0x9020)
	if out := firmware(t, m, 0x805, in, len(in)); out[0] != 0x3 {
		t.Fatalf("MGIR failure status %#x, want BAD_PARAM", out[0])
	}
}

func TestAccessRegisterKeepsUnhandledRegistersInTheModel(t *testing.T) {
	m, _ := newTestModel(t)
	m.enabled, m.initialized = true, true
	m.RegisterAccess = func(uint16, bool, []byte) (byte, bool) { return 0, false }
	in := make([]byte, 80)
	binary.BigEndian.PutUint16(in[6:8], 1)
	binary.BigEndian.PutUint16(in[10:12], 0x6001)
	if out := firmware(t, m, 0x805, in, 80); out[0] != 0 {
		t.Fatalf("NODE_DESC with an unhandling hook: status %#x", out[0])
	}
	binary.BigEndian.PutUint16(in[10:12], 0x9024)
	if out := firmware(t, m, 0x805, in, 80); out[0] != 2 {
		t.Fatalf("unhandled MNVDA: status %#x, want BAD_OP", out[0])
	}
}
