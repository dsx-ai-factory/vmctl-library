// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestControlChannelRetryAndReplyOwnership(t *testing.T) {
	var c ControlChannel
	r := make([]byte, PPCCRegisterSize)
	binary.BigEndian.PutUint32(r, 1<<16|6)
	p, err := c.Begin(r)
	if err != nil || len(p) != 260 || binary.LittleEndian.Uint32(p[8:]) != 6 {
		t.Fatal(err, p)
	}
	if p, err := c.Begin(r); err != nil || p != nil {
		t.Fatal("retry resent", err)
	}
	other := bytes.Clone(r)
	other[7] = 1
	if _, err := c.Begin(other); err != ErrBusy {
		t.Fatal(err)
	}
	reply := make([]byte, 20)
	binary.LittleEndian.PutUint32(reply, 0x8001)
	if err := c.Deliver(reply); err != ErrPermission || c.Ready() {
		t.Fatal("accepted foreign token", err)
	}
	binary.LittleEndian.PutUint32(reply, 0x8000)
	binary.LittleEndian.PutUint32(reply[8:], 6)
	binary.LittleEndian.PutUint32(reply[16:], 200)
	if err := c.Deliver(reply); err != nil {
		t.Fatal(err)
	}
	clear(reply)
	result, status, err := c.Take()
	if err != nil || status != 0 || binary.BigEndian.Uint32(result) != 1<<16|6 || binary.BigEndian.Uint32(result[8:]) != 200 {
		t.Fatal(result, status, err)
	}
	if _, _, err := c.Take(); err != ErrBusy {
		t.Fatal(err)
	}
	p, err = c.Begin(r)
	if err != nil || binary.LittleEndian.Uint16(p) != 1 {
		t.Fatal(err, p)
	}
	c.CancelUnsent()
	if c.Ready() {
		t.Fatal("cancel retained reply")
	}
}

func TestPPCCMalformedEnvelope(t *testing.T) {
	for _, first := range []uint32{6, 2<<16 | 6, 1<<16 | 1<<28 | 6, 1<<16 | 1<<14 | 6} {
		r := make([]byte, PPCCRegisterSize)
		binary.BigEndian.PutUint32(r, first)
		if _, err := EncodePPCC(r, 0); err == nil {
			t.Fatalf("accepted %x", first)
		}
	}
	for _, n := range []int{0, 7, 8, 19, 21, 264} {
		r := make([]byte, n)
		if n >= 4 {
			binary.LittleEndian.PutUint32(r, 0x8000)
		}
		if _, _, err := DecodePPCC(r, 0); err == nil {
			t.Fatal("accepted size", n)
		}
	}
	r := make([]byte, 8)
	binary.LittleEndian.PutUint32(r, 3<<24|0x8000)
	if out, status, err := DecodePPCC(r, 0); err != nil || status != 3 || out != nil {
		t.Fatal(out, status, err)
	}
}

func TestPortUpdatesSerializeWithPPCC(t *testing.T) {
	var c ControlChannel
	register := make([]byte, PPCCRegisterSize)
	binary.BigEndian.PutUint32(register, 1<<16|6)
	packet, err := c.BeginPortUpdate(1, 300, true)
	if err != nil || len(packet) != 32 || !c.PortUpdatePending() {
		t.Fatal(packet, err)
	}
	clear(packet) // The caller cannot mutate the retry fingerprint.
	if retry, err := c.BeginPortUpdate(1, 300, true); err != nil || retry != nil {
		t.Fatal("resent accepted update", retry, err)
	}
	if _, err := c.BeginPortUpdate(1, 400, true); err != ErrBusy {
		t.Fatal("overwrote in-flight speed", err)
	}
	if _, err := c.Begin(register); err != ErrBusy {
		t.Fatal("PPCC replaced port update", err)
	}
	if _, err := c.TakePortUpdate(); err != ErrBusy {
		t.Fatal("invented completion", err)
	}
	reply := make([]byte, 8)
	binary.LittleEndian.PutUint32(reply, 0x8001)
	if err := c.Deliver(reply); err != ErrPermission {
		t.Fatal("accepted foreign reply", err)
	}
	binary.LittleEndian.PutUint32(reply, 7<<24|0x8000)
	if err := c.Deliver(reply); err != nil {
		t.Fatal(err)
	}
	if _, _, err := c.Take(); err != ErrBusy || !c.Ready() {
		t.Fatal("wrong consumer stole reply", err)
	}
	if status, err := c.TakePortUpdate(); err != nil || status != 7 || c.PortUpdatePending() {
		t.Fatal("lost actual program error", status, err)
	}
	packet, err = c.Begin(register)
	if err != nil || binary.LittleEndian.Uint16(packet) != 1 {
		t.Fatal("token not shared", packet, err)
	}
	if _, err := c.BeginPortUpdate(0, 300, true); err != ErrBusy {
		t.Fatal("update replaced PPCC", err)
	}
	c.CancelUnsent()
	packet, err = c.BeginPortUpdate(0, 300, false)
	if err != nil || binary.LittleEndian.Uint16(packet) != 2 {
		t.Fatal(packet, err)
	}
	binary.LittleEndian.PutUint32(reply, 0x8000)
	if err := c.Deliver(reply); err != ErrPermission {
		t.Fatal("accepted stale update reply", err)
	}
	binary.LittleEndian.PutUint32(reply, 0x8002)
	if err := c.Deliver(reply); err != nil {
		t.Fatal(err)
	}
	if status, err := c.TakePortUpdate(); err != nil || status != 0 {
		t.Fatal(status, err)
	}
}
