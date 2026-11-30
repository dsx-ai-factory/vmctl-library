// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import (
	"encoding/binary"
	"testing"
)

func TestPublicOutboxResourceRequests(t *testing.T) {
	uar := make([]byte, 80)
	binary.BigEndian.PutUint16(uar, CreateObject)
	binary.BigEndian.PutUint16(uar[2:], 7)
	binary.BigEndian.PutUint16(uar[6:], UARObject)
	binary.BigEndian.PutUint32(uar[36:], 0x11223344)
	owner, process, status := DecodeUARCreate(uar, 16)
	if owner != 7 || process != 0x11223344 || status != 0 {
		t.Fatal(owner, process, status)
	}
	outbox := append([]byte(nil), uar...)
	binary.BigEndian.PutUint16(outbox[6:], OutboxObject)
	binary.BigEndian.PutUint32(outbox[32:], 0x11223344)
	binary.BigEndian.PutUint32(outbox[36:], 0x55667788)
	binary.BigEndian.PutUint32(outbox[40:], 3)
	r, status := DecodeOutboxCreate(outbox, 16)
	if status != 0 || r != (OutboxCreate{7, 0x11223344, 0x55667788, false}) {
		t.Fatal(r, status)
	}
	outbox[43] = 7
	if r, s := DecodeOutboxCreate(outbox, 16); s != 0 || !r.PCC {
		t.Fatal(r, s)
	}
	outbox[43] = 3
	for _, offset := range []int{4, 8, 12, 16, 24, 28, 44, 79} {
		bad := append([]byte(nil), outbox...)
		bad[offset] = 1
		if _, s := DecodeOutboxCreate(bad, 16); s != 3 {
			t.Fatal(offset, s)
		}
		bad = append([]byte(nil), uar...)
		bad[offset] = 1
		if _, _, s := DecodeUARCreate(bad, 16); s != 3 {
			t.Fatal(offset, s)
		}
	}
	if _, _, s := DecodeUARCreate(uar[:79], 16); s != 0x50 {
		t.Fatal(s)
	}
	if _, s := DecodeOutboxCreate(outbox, 15); s != 0x51 {
		t.Fatal(s)
	}
}
