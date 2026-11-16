// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"testing"
)

func TestProcessQueryResourcesAndExit(t *testing.T) {
	p, err := NewProcesses(1, 4, 8192, 8192)
	if err != nil {
		t.Fatal(err)
	}
	raw := minimalImage()
	binary.LittleEndian.PutUint64(raw[24:], 0x40000004)
	binary.LittleEndian.PutUint64(raw[96:], 8)
	binary.LittleEndian.PutUint32(raw[132:], 0x73)
	id, entry, err := p.CreateImage(7, raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.BindHeap(7, id, 99, 0x100000000, 4096, 12); err != nil {
		t.Fatal(err)
	}
	out := bytes.Repeat([]byte{0xaa}, 272)
	if err := p.QueryProcess(8, id, out); err != ErrPermission || !bytes.Equal(out, bytes.Repeat([]byte{0xaa}, 272)) {
		t.Fatal(err)
	}
	if err := p.QueryProcess(7, id, out); err != nil {
		t.Fatal(err)
	}
	dumem := binary.BigEndian.Uint32(out[28:])
	if out[27] != 0 || dumem == 0 || binary.BigEndian.Uint64(out[56:]) != 0x100000000 || binary.BigEndian.Uint64(out[64:]) != 0x40000000 {
		t.Fatal(out)
	}
	if err := p.DUMEMExtent(7, dumem, 0, 4096); err != nil {
		t.Fatal(err)
	}
	if err := p.BindUAR(7, id, 3); err != nil {
		t.Fatal(err)
	}
	if err := p.BindOutboxConfiguration(7, id, 5, 3); err != nil {
		t.Fatal(err)
	}
	if err := p.SetDefaultOutbox(7, id, 5); err != nil {
		t.Fatal(err)
	}
	if err := p.QueryProcess(7, id, out); err != nil || binary.BigEndian.Uint32(out[104:]) != 5 {
		t.Fatal(err, out)
	}
	thread := &Thread{PC: entry}
	thread.X[17] = 4
	thread.X[10] = 0x40
	var exit *ProcessExit
	if err := p.Run(context.Background(), 7, id, thread, 1); !errors.As(err, &exit) {
		t.Fatal(err)
	}
	if err := p.QueryProcess(7, id, out); err != nil || out[27] != 0x40 {
		t.Fatal(err, out[27])
	}
	if err := p.DUMEMExtent(7, dumem, 0, 1); err != ErrClosed {
		t.Fatal(err)
	}
	if err := p.Destroy(7, id); err != nil {
		t.Fatal(err)
	}
	if err := p.QueryProcess(7, id, out); err != ErrPermission {
		t.Fatal(err)
	}
}
