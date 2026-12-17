// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"
)

func imageRequest(t *testing.T, key uint32, address uint64, size int) Request {
	t.Helper()
	wire := make([]byte, 272)
	binary.BigEndian.PutUint16(wire, CreateObject)
	binary.BigEndian.PutUint16(wire[2:], 7)
	binary.BigEndian.PutUint16(wire[6:], ProcessObject)
	binary.BigEndian.PutUint32(wire[32:], key)
	binary.BigEndian.PutUint32(wire[36:], uint32(size))
	binary.BigEndian.PutUint64(wire[40:], address)
	r, status := DecodeRequest(wire, 16)
	if status != 0 {
		t.Fatal(status)
	}
	return r
}
func TestRegisteredImageSnapshot(t *testing.T) {
	guest := minimalImage()
	r := imageRequest(t, 0x123, 0x10000, len(guest))
	calls := 0
	reader := func(owner uint16, key uint32, address uint64, dst []byte) error {
		calls++
		if owner != 7 || key != 0x123 || address != 0x10000 {
			t.Fatal(owner, key, address)
		}
		copy(dst, guest)
		return nil
	}
	raw, err := ReadProcessImage(7, r, reader)
	if err != nil || !bytes.Equal(raw, guest) {
		t.Fatal(err)
	}
	clear(guest)
	if _, err := LoadImage(raw, nil, 4096, 4); err != nil {
		t.Fatal("snapshot changed after guest buffer reuse", err)
	}
	if _, err := ReadProcessImage(8, r, reader); err != ErrPermission || calls != 1 {
		t.Fatal(err, calls)
	}
	for _, size := range []int{0, 63, maxImageFile + 1} {
		bad := imageRequest(t, 0x123, 0x10000, size)
		if _, err := ReadProcessImage(7, bad, reader); err != ErrRange || calls != 1 {
			t.Fatal(err, calls)
		}
	}
	r = imageRequest(t, 0x123, ^uint64(0)-32, 256)
	if _, err := ReadProcessImage(7, r, reader); err != ErrRange {
		t.Fatal(err)
	}
	fault := errors.New("revoked MR")
	r = imageRequest(t, 0x123, 0x10000, 256)
	raw, err = ReadProcessImage(7, r, func(uint16, uint32, uint64, []byte) error { return fault })
	if err != fault || raw != nil {
		t.Fatal(err, raw)
	}
}

func TestProcessDetachedSignatureSource(t *testing.T) {
	r := imageRequest(t, 0x123, 0x10000, 256)
	calls := 0
	read := func(owner uint16, key uint32, address uint64, dst []byte) error {
		calls++
		if owner != 7 || key != 0xfbfa || address != 0x20000 || len(dst) != 0xdf8 {
			t.Fatal("signature source", owner, key, address, len(dst))
		}
		return nil
	}
	if err := ValidateProcessSignatureReference(7, r, read); err != nil || calls != 0 {
		t.Fatal("absent signature", err)
	}
	binary.BigEndian.PutUint64(r.Context[72:], 0x20000)
	binary.BigEndian.PutUint32(r.Context[80:], 0xdf8)
	binary.BigEndian.PutUint32(r.Context[84:], 0xfbfa)
	if !BaselineProcessContext(r) {
		t.Fatal("public detached signature descriptor rejected")
	}
	if err := ValidateProcessSignatureReference(7, r, read); err != nil || calls != 1 {
		t.Fatal(err, calls)
	}
	if err := ValidateProcessSignatureReference(8, r, read); err != ErrPermission || calls != 1 {
		t.Fatal("foreign owner", err)
	}
	if err := ValidateProcessSignatureReference(7, r, func(uint16, uint32, uint64, []byte) error { return ErrPermission }); err != ErrPermission {
		t.Fatal("revoked MR", err)
	}
	for _, change := range []func(*Request){
		func(r *Request) { binary.BigEndian.PutUint32(r.Context[80:], 1<<20+1) },
		func(r *Request) { binary.BigEndian.PutUint32(r.Context[80:], 0) },
		func(r *Request) { binary.BigEndian.PutUint32(r.Context[84:], 0) },
		func(r *Request) { binary.BigEndian.PutUint64(r.Context[72:], ^uint64(0)-1) },
		func(r *Request) { r.Context[88] = 1 },
	} {
		bad := r
		change(&bad)
		if BaselineProcessContext(bad) {
			t.Fatal("invalid descriptor accepted")
		}
		if err := ValidateProcessSignatureReference(7, bad, read); err != ErrRange || calls != 1 {
			t.Fatal("invalid descriptor read", err, calls)
		}
	}
}
