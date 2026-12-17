// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dma

import (
	"encoding/binary"
	"reflect"
	"testing"
)

func TestKLMDecodeAndResolve(t *testing.T) {
	// Three discontiguous child ranges and one padding entry.
	wire := make([]byte, 64)
	expected := []KLM{{Key: 0x142, Address: 0x12340000, Length: 8}, {Key: 0x256, Address: 0x98760000, Length: 16}, {Key: 0x378, Address: 0xabcd0000, Length: 4}}
	for i, e := range expected {
		binary.BigEndian.PutUint32(wire[i*16:], e.Length)
		binary.BigEndian.PutUint32(wire[i*16+4:], e.Key)
		binary.BigEndian.PutUint64(wire[i*16+8:], e.Address)
	}
	entries, err := DecodeKLM(wire)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(entries, expected) {
		t.Fatalf("decoded %v", entries)
	}
	got, err := ResolveKLM(entries, 6, 20)
	if err != nil {
		t.Fatal(err)
	}
	want := []KLM{{Key: 0x142, Address: 0x12340006, Length: 2}, {Key: 0x256, Address: 0x98760000, Length: 16}, {Key: 0x378, Address: 0xabcd0000, Length: 2}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ranges %v, want %v", got, want)
	}
	for _, tc := range []struct{ offset, length uint64 }{{28, 0}, {8, 16}, {0, 28}} {
		if _, err := ResolveKLM(entries, tc.offset, tc.length); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct{ offset, length uint64 }{{29, 0}, {28, 1}, {0, 29}, {1, ^uint64(0)}, {^uint64(0), 1}} {
		if got, err := ResolveKLM(entries, tc.offset, tc.length); err == nil || got != nil {
			t.Fatalf("invalid range accepted: %+v, %v", tc, got)
		}
	}
	// Decoding must not retain the guest's mutable descriptor storage.
	clear(wire)
	if !reflect.DeepEqual(entries, expected) {
		t.Fatal("entries changed with wire buffer")
	}
}

func TestKLMRejectMalformedLists(t *testing.T) {
	for _, n := range []int{1, 15, 17, (MaxKLMEntries + 1) * 16} {
		if got, err := DecodeKLM(make([]byte, n)); err == nil || got != nil {
			t.Fatal("invalid wire size accepted", n)
		}
	}
	for _, e := range []KLM{{Key: 1}, {Length: 1<<31 + 1}, {Address: ^uint64(0), Length: 1}} {
		wire := make([]byte, 16)
		binary.BigEndian.PutUint32(wire, e.Length)
		binary.BigEndian.PutUint32(wire[4:], e.Key)
		binary.BigEndian.PutUint64(wire[8:], e.Address)
		if got, err := DecodeKLM(wire); err == nil || got != nil {
			t.Fatal("malformed entry decoded", e)
		}
		if got, err := ResolveKLM([]KLM{{Key: 1, Length: 4}, e}, 0, 1); err == nil || got != nil {
			t.Fatal("malformed tail ignored", e)
		}
	}
	wire := make([]byte, 32)
	binary.BigEndian.PutUint32(wire[16:], 1)
	if _, err := DecodeKLM(wire); err == nil {
		t.Fatal("live entry after padding accepted")
	}
	entries := make([]KLM, MaxKLMEntries+1)
	if _, err := ResolveKLM(entries, 0, 0); err == nil {
		t.Fatal("entry limit ignored")
	}
}

func TestKLMCapacityBoundaries(t *testing.T) {
	entries := make([]KLM, MaxKLMEntries)
	for i := range entries {
		entries[i] = KLM{Key: uint32(i + 1), Length: 1 << 31}
	}
	total := uint64(MaxKLMEntries) << 31
	got, err := ResolveKLM(entries, total-1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Key != MaxKLMEntries || got[0].Address != 1<<31-1 || got[0].Length != 1 {
		t.Fatalf("last byte: %v", got)
	}
	if _, err := ResolveKLM(entries, total, 1); err == nil {
		t.Fatal("capacity overflow accepted")
	}
	if got, err := ResolveKLM(nil, 0, 0); err != nil || len(got) != 0 {
		t.Fatal("empty range", got, err)
	}
	if _, err := ResolveKLM(nil, 0, 1); err == nil {
		t.Fatal("nonempty range from empty list")
	}
}
