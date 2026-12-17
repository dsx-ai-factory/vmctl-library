// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import (
	"bytes"
	"errors"
	"sync"
	"testing"

	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dma"
)

var _ dma.Memory = (*Space)(nil)

func space(t *testing.T, n uint64, regions int) *Space {
	t.Helper()
	s, err := NewSpace(n, regions)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestProcessIsolationAndLifetime(t *testing.T) {
	a, b := space(t, 16, 2), space(t, 16, 2)
	initial := []byte{1, 2, 3}
	for _, s := range []*Space{a, b} {
		if err := s.Map(0x1000, 8, Readable|Writable, initial); err != nil {
			t.Fatal(err)
		}
	}
	initial[0] = 99
	if err := a.Write(0x1000, []byte{9}); err != nil {
		t.Fatal(err)
	}
	got := make([]byte, 8)
	if err := b.Read(0x1000, got); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, []byte{1, 2, 3, 0, 0, 0, 0, 0}) {
		t.Fatal(got)
	}
	if err := a.Unmap(0x1000); err != nil {
		t.Fatal(err)
	}
	if err := a.Read(0x1000, got); !errors.Is(err, ErrRange) {
		t.Fatal(err)
	}
	if err := a.Map(0x1000, 16, Readable, nil); err != nil {
		t.Fatal(err)
	}
	if err := a.Read(0x1000, got); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, make([]byte, 8)) {
		t.Fatal("unmapped bytes survived", got)
	}
	a.Close()
	a.Close()
	for _, err := range []error{a.Read(0x1000, got), a.Write(0x1000, nil), a.Fetch(0x1000, got), a.Unmap(0x1000), a.Map(0x2000, 1, Readable, nil)} {
		if !errors.Is(err, ErrClosed) {
			t.Fatal(err)
		}
	}
	if err := b.Read(0x1000, got); err != nil || got[0] != 1 {
		t.Fatal(err, got)
	}
}

func TestPermissionsAndAtomicAccess(t *testing.T) {
	s := space(t, 16, 4)
	for i, p := range []Permission{Readable | Writable, Readable, Executable, Writable} {
		if err := s.Map(uint64(4*i), 4, p, []byte{1, 2, 3, 4}); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		address uint64
		size    int
		err     error
	}{
		{3, 2, ErrRange}, {4, 1, ErrPermission}, {8, 1, ErrPermission}, {^uint64(0), 2, ErrRange},
	} {
		if err := s.Write(tc.address, make([]byte, tc.size)); !errors.Is(err, tc.err) {
			t.Fatal(tc, err)
		}
	}
	got := []byte{9, 9}
	if err := s.Read(3, got); !errors.Is(err, ErrRange) || !bytes.Equal(got, []byte{9, 9}) {
		t.Fatal(err, got)
	}
	if err := s.Read(8, got); !errors.Is(err, ErrPermission) {
		t.Fatal(err)
	}
	if err := s.Read(12, got); !errors.Is(err, ErrPermission) {
		t.Fatal(err)
	}
	if err := s.Fetch(8, got); err != nil || !bytes.Equal(got, []byte{1, 2}) {
		t.Fatal(err, got)
	}
	if err := s.Fetch(0, got); !errors.Is(err, ErrPermission) {
		t.Fatal(err)
	}
	got = make([]byte, 4)
	if err := s.Read(0, got); err != nil || !bytes.Equal(got, []byte{1, 2, 3, 4}) {
		t.Fatal(err, got)
	}
}

func TestMappingValidationAndBudgetRecovery(t *testing.T) {
	s := space(t, 8, 2)
	if err := s.Map(100, 4, Readable, nil); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		base, size uint64
		p          Permission
		initial    []byte
		err        error
	}{
		{99, 2, Readable, nil, ErrRange}, {101, 2, Readable, nil, ErrRange},
		{200, 0, Readable, nil, ErrRange}, {^uint64(0), 1, Readable, nil, ErrRange},
		{200, 1, Readable, []byte{1, 2}, ErrRange}, {200, 1, 8, nil, ErrPermission},
		{200, 1, 0, nil, ErrPermission}, {200, 5, Readable, nil, ErrLimit},
	} {
		if err := s.Map(tc.base, tc.size, tc.p, tc.initial); !errors.Is(err, tc.err) {
			t.Fatal(tc, err)
		}
	}
	if err := s.Unmap(101); !errors.Is(err, ErrRange) {
		t.Fatal(err)
	}
	if err := s.Map(104, 4, Readable, nil); err != nil {
		t.Fatal("failed requests consumed budget", err)
	}
	if err := s.Map(200, 1, Readable, nil); !errors.Is(err, ErrLimit) {
		t.Fatal(err)
	}
	if err := s.Unmap(100); err != nil {
		t.Fatal(err)
	}
	if err := s.Map(200, 4, Readable, nil); err != nil {
		t.Fatal(err)
	}
	var zero Space
	if err := zero.Map(0, 1, Readable, nil); !errors.Is(err, ErrLimit) {
		t.Fatal(err)
	}
	for _, n := range []uint64{0, ^uint64(0)} {
		if _, err := NewSpace(n, 1); !errors.Is(err, ErrLimit) {
			t.Fatal(err)
		}
	}
	if _, err := NewSpace(1, 0); !errors.Is(err, ErrLimit) {
		t.Fatal(err)
	}
}

func TestConcurrentCloseAndAccess(t *testing.T) {
	s := space(t, 64, 1)
	if err := s.Map(0, 64, Readable|Writable|Executable, nil); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			buf := make([]byte, 8)
			for j := 0; j < 100; j++ {
				for _, err := range []error{s.Read(0, buf), s.Write(0, buf), s.Fetch(0, buf)} {
					if err != nil && !errors.Is(err, ErrClosed) {
						t.Error(err)
					}
				}
			}
		}()
	}
	s.Close()
	wg.Wait()
}
