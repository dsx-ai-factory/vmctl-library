// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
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

func TestPendingRetainsInputAndOutputMailboxSnapshots(t *testing.T) {
	mem := memory(make([]byte, 65536))
	tr := Transport{Memory: mem, Queue: 0x1000}
	descriptor := func(mailbox uint64, token byte) [64]byte {
		var d [64]byte
		d[0], d[60], d[63] = 7, token, 1
		binary.BigEndian.PutUint32(d[4:], 16)
		binary.BigEndian.PutUint32(d[56:], 528)
		binary.BigEndian.PutUint64(d[48:], mailbox)
		mem[mailbox+573] = token
		d[16] = 0x57
		d[61] = ^XOR(d[:])
		return d
	}
	d := descriptor(0x8000, 42)
	ready := false
	_, err := tr.Command(&d, func(in, out []byte) error {
		return &Pending{Poll: func(output []byte) bool {
			if !ready {
				return false
			}
			output[0], output[16] = in[0], 0xab
			return true
		}}
	})
	var pending *Pending
	if !errors.As(err, &pending) {
		t.Fatal(err)
	}
	d[16] = 0x99
	// Reuse the transport's output-chain scratch space with another command.
	other := descriptor(0x9000, 43)
	if status, err := tr.Command(&other, func(in, out []byte) error { out[16] = 0xcd; return nil }); status != 0 || err != nil {
		t.Fatal(status, err)
	}
	if done, err := pending.Resume(); done || err != nil || mem[0x8000] != 0 {
		t.Fatal("pending command wrote early")
	}
	ready = true
	if done, err := pending.Resume(); !done || err != nil {
		t.Fatal(done, err)
	}
	if d[32] != 0x57 || mem[0x8000] != 0xab || mem[0x9000] != 0xcd {
		t.Fatal("command snapshots aliased subsequent command or mutable guest input")
	}
}
