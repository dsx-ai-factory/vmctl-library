// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: Apache-2.0
package command

import (
	"encoding/binary"
	"errors"
	"testing"
)

type memory []byte

func (m memory) Read(a uint64, b []byte) error  { copy(b, m[a:]); return nil }
func (m memory) Write(a uint64, b []byte) error { copy(m[a:], b); return nil }
func TestMalformedOutputPreventsDispatch(t *testing.T) {
	m := memory(make([]byte, 65536))
	tr := Transport{Memory: m, Queue: 0x1000}
	var d [64]byte
	d[0] = 7
	d[60] = 0x42
	d[63] = 1
	binary.BigEndian.PutUint32(d[4:], 16)
	binary.BigEndian.PutUint32(d[56:], 528)
	binary.BigEndian.PutUint64(d[48:], 0x8000)
	// Deliberately wrong output token: no stateful command may run.
	d[61] = ^XOR(d[:])
	calls := 0
	status, err := tr.Command(&d, func(in, out []byte) error { calls++; return nil })
	if err != nil || status != 2 || calls != 0 {
		t.Fatalf("status %d calls %d err %v", status, calls, err)
	}
	m[0x8000+573] = 0x42
	status, err = tr.Command(&d, func(in, out []byte) error { calls++; out[16] = 0xab; return nil })
	if err != nil || status != 0 || calls != 1 || m[0x8000] != 0xab {
		t.Fatalf("valid command: %d %d %v", status, calls, err)
	}
}

func TestDispatchErrorIsNotReclassifiedAsTransportFailure(t *testing.T) {
	var d [64]byte
	d[0] = 7
	d[63] = 1
	binary.BigEndian.PutUint32(d[4:], 16)
	binary.BigEndian.PutUint32(d[56:], 16)
	d[61] = ^XOR(d[:])
	want := errors.New("device command failure")
	tr := Transport{Memory: memory(make([]byte, 4096))}
	status, err := tr.Command(&d, func([]byte, []byte) error { return want })
	if status != 6 || err != want {
		t.Fatalf("status %d err %v", status, err)
	}
}
