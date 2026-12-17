// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func minimalImage() []byte {
	b := make([]byte, 256)
	copy(b, []byte{0x7f, 'E', 'L', 'F', 2, 1, 1})
	put16 := func(off int, v uint16) { binary.LittleEndian.PutUint16(b[off:], v) }
	put32 := func(off int, v uint32) { binary.LittleEndian.PutUint32(b[off:], v) }
	put64 := func(off int, v uint64) { binary.LittleEndian.PutUint64(b[off:], v) }
	put16(16, 2)
	put16(18, 243)
	put32(20, 1)
	put64(24, 0x40000000)
	put64(32, 64)
	put64(40, 192)
	put16(52, 64)
	put16(54, 56)
	put16(56, 1)
	put16(58, 64)
	put16(60, 1)
	put32(64, 1)
	put32(68, 5)
	put64(72, 128)
	put64(80, 0x40000000)
	put64(96, 4)
	put64(104, 16)
	put64(112, 1)
	put32(128, 0x00008067) // jalr zero, 0(ra)
	return b
}

func TestLoadImageIsolationAndPermissions(t *testing.T) {
	raw := minimalImage()
	image, err := LoadImage(raw, nil, 64, 2)
	if err != nil {
		t.Fatal(err)
	}
	clear(raw)
	got := make([]byte, 16)
	if err := image.memory.Fetch(image.entry, got); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, []byte{0x67, 0x80, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}) {
		t.Fatal(got)
	}
	if err := image.memory.Write(image.entry, []byte{0}); err != ErrPermission {
		t.Fatal(err)
	}
	image.memory.Close()
}

func TestProcessImagePublication(t *testing.T) {
	p, err := NewProcesses(1, 4, 64, 64)
	if err != nil {
		t.Fatal(err)
	}
	if id, entry, err := p.CreateImage(7, []byte("bad ELF"), nil); err == nil || id != 0 || entry != 0 {
		t.Fatal(id, entry, err)
	}
	id, entry, err := p.CreateImage(7, minimalImage(), nil)
	if err != nil || id != 1 || entry != 0x40000000 {
		t.Fatal(id, entry, err)
	}
	buf := make([]byte, 4)
	if err := p.Fetch(8, id, entry, buf); err != ErrPermission {
		t.Fatal(err)
	}
	if err := p.Fetch(7, id, entry, buf); err != nil || !bytes.Equal(buf, []byte{0x67, 0x80, 0, 0}) {
		t.Fatal(err, buf)
	}
	if err := p.Write(7, id, entry, buf); err != ErrPermission {
		t.Fatal(err)
	}
	p.Reset()
	if err := p.Fetch(7, id, entry, buf); err != ErrPermission {
		t.Fatal(err)
	}
	id2, _, err := p.CreateImage(7, minimalImage(), nil)
	if err != nil || id2 <= id {
		t.Fatal(id2, err)
	}
}

func TestLoadImageRejectsMalformed(t *testing.T) {
	for _, mutate := range []func([]byte){
		func(b []byte) { b[4] = 1 },
		func(b []byte) { b[18] = 183 },
		func(b []byte) { b[56] = 65 },
		func(b []byte) { binary.LittleEndian.PutUint64(b[40:], ^uint64(0)) },
		func(b []byte) { binary.LittleEndian.PutUint64(b[96:], 17) },
		func(b []byte) { binary.LittleEndian.PutUint64(b[80:], ^uint64(0)-1) },
		func(b []byte) { binary.LittleEndian.PutUint64(b[24:], 0x40000010) },
		func(b []byte) { b[68] = 6 },
		func(b []byte) { binary.LittleEndian.PutUint64(b[112:], 3) },
	} {
		b := minimalImage()
		mutate(b)
		if image, err := LoadImage(b, nil, 64, 2); err == nil || image != nil {
			t.Fatal("accepted malformed image")
		}
	}
	if _, err := LoadImage(minimalImage(), nil, 15, 2); err != ErrLimit {
		t.Fatal(err)
	}
}

func TestRISCVCallRelocation(t *testing.T) {
	// AUIPC ra,0; JALR ra,0(ra) -> target 0x48000000 from 0x40000000.
	code := []byte{0x97, 0, 0, 0, 0xe7, 0x80, 0, 0}
	if err := relocateCall(code, 0x40000000, 0x48000000); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(code, []byte{0x97, 0, 0, 8, 0xe7, 0x80, 0, 0}) {
		t.Fatalf("%x", code)
	}
	before := bytes.Clone(code)
	if err := relocateCall(code, 0, 0x80000000); err == nil {
		t.Fatal("accepted out-of-range call")
	}
	if !bytes.Equal(before, code) {
		t.Fatal("failed relocation changed instructions")
	}
	code[0] = 0x13
	if err := relocateCall(code, 0x40000000, 0x48000000); err == nil {
		t.Fatal("accepted non-call")
	}
}

func TestPublicSPCXImages(t *testing.T) {
	root := os.Getenv("VMCTL_PUBLIC_PCC_FIXTURES")
	if root == "" {
		t.Skip("public SDK fixture directory not supplied")
	}
	files, err := filepath.Glob(filepath.Join(root, "spcx-device-*.elf"))
	if err != nil || len(files) != 4 {
		t.Fatal(files, err)
	}
	libs := make(map[string][]byte)
	for _, name := range []string{"libflexio-al.so", "libflexio-al-cp.so"} {
		libs[name], err = os.ReadFile(filepath.Join(root, "sdk/opt/mellanox/flexio/lib/cx9", name))
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range files {
		t.Run(filepath.Base(name), func(t *testing.T) {
			raw, err := os.ReadFile(name)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := LoadImage(raw, nil, 1<<20, 16); err == nil {
				t.Fatal("missing device library accepted")
			}
			image, err := LoadImage(raw, libs, 1<<20, 16)
			if err != nil {
				t.Fatal(err)
			}
			defer image.memory.Close()
			buf := make([]byte, 4)
			if err := image.memory.Fetch(image.entry, buf); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(buf, []byte{0x23, 0x30, 0x35, 0}) {
				t.Fatalf("unexpected public entry: %x", buf)
			}
		})
	}
}

func FuzzLoadImage(f *testing.F) {
	f.Add(minimalImage())
	f.Fuzz(func(t *testing.T, b []byte) {
		before := bytes.Clone(b)
		image, err := LoadImage(b, nil, 4096, 4)
		if !bytes.Equal(b, before) {
			t.Fatal("loader modified caller input")
		}
		if err != nil {
			if image != nil {
				t.Fatal("published failed image")
			}
			return
		}
		defer image.memory.Close()
		if err := image.memory.Fetch(image.entry, make([]byte, 1)); err != nil {
			t.Fatal("unfetchable entry", err)
		}
	})
}
