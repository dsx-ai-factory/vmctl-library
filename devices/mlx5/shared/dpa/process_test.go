// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import (
	"errors"
	"sync"
	"testing"
)

func processes(t *testing.T) *Processes {
	t.Helper()
	p, err := NewProcesses(2, 2, 16, 32)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func create(t *testing.T, p *Processes, owner uint16) Handle {
	t.Helper()
	id, err := p.Create(owner)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Map(owner, id, 0x1000, 16, Readable|Writable|Executable, []byte{byte(owner)}); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestOwnerChecksAndRevocation(t *testing.T) {
	p := processes(t)
	a, b := create(t, p, 1), create(t, p, 2)
	buf := []byte{99}
	for _, id := range []Handle{a, 999} {
		for _, err := range []error{
			p.Read(2, id, 0x1000, buf), p.Write(2, id, 0x1000, buf),
			p.Fetch(2, id, 0x1000, buf), p.Unmap(2, id, 0x1000),
			p.Map(2, id, 0, 1, Readable, nil), p.Destroy(2, id),
		} {
			if !errors.Is(err, ErrPermission) {
				t.Fatal(err)
			}
		}
	}
	if buf[0] != 99 {
		t.Fatal("unauthorized read changed output")
	}
	if err := p.Read(1, a, 0x1000, buf); err != nil || buf[0] != 1 {
		t.Fatal(err, buf)
	}
	p.DestroyOwner(1)
	if err := p.Read(1, a, 0x1000, buf); !errors.Is(err, ErrPermission) {
		t.Fatal(err)
	}
	if err := p.Read(2, b, 0x1000, buf); err != nil || buf[0] != 2 {
		t.Fatal(err, buf)
	}
	c := create(t, p, 1)
	if c <= b {
		t.Fatal("handle reused")
	}
	p.Reset()
	d := create(t, p, 1)
	if d <= c {
		t.Fatal("reset reused handle")
	}
	for _, id := range []Handle{a, c} {
		if err := p.Write(1, id, 0x1000, []byte{77}); !errors.Is(err, ErrPermission) {
			t.Fatal(err)
		}
	}
	if err := p.Read(1, d, 0x1000, buf); err != nil || buf[0] != 1 {
		t.Fatal(err, buf)
	}
}

func TestProcessLimitsAndDestroy(t *testing.T) {
	p := processes(t)
	a, b := create(t, p, 1), create(t, p, 1)
	if _, err := p.Create(1); !errors.Is(err, ErrLimit) {
		t.Fatal(err)
	}
	if err := p.Destroy(1, a); err != nil {
		t.Fatal(err)
	}
	if err := p.Destroy(1, a); !errors.Is(err, ErrPermission) {
		t.Fatal(err)
	}
	c := create(t, p, 1)
	if c <= b {
		t.Fatal("destroy reused handle")
	}
	p.Reset()
	p.next = ^Handle(0)
	if _, err := p.Create(1); !errors.Is(err, ErrLimit) {
		t.Fatal("handle wrapped", err)
	}
	for _, args := range []struct {
		n, regions  int
		size, total uint64
	}{
		{0, 1, 1, 1}, {1, 0, 1, 1}, {1, 1, 0, 1}, {2, 1, 16, 31},
		{2, 1, ^uint64(0), ^uint64(0)},
	} {
		if _, err := NewProcesses(args.n, args.regions, args.size, args.total); !errors.Is(err, ErrLimit) {
			t.Fatal(args, err)
		}
	}
	var zero Processes
	if _, err := zero.Create(1); !errors.Is(err, ErrLimit) {
		t.Fatal(err)
	}
}

func TestConcurrentRevocation(t *testing.T) {
	p := processes(t)
	id := create(t, p, 1)
	var wg sync.WaitGroup
	ready := make(chan struct{}, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			buf := []byte{1}
			if err := p.Read(1, id, 0x1000, buf); err != nil {
				t.Error(err)
			}
			ready <- struct{}{}
			for j := 0; j < 100; j++ {
				for _, err := range []error{p.Read(1, id, 0x1000, buf), p.Write(1, id, 0x1000, buf), p.Fetch(1, id, 0x1000, buf)} {
					if err != nil && !errors.Is(err, ErrPermission) {
						t.Error(err)
					}
				}
			}
		}()
	}
	for i := 0; i < 8; i++ {
		<-ready
	}
	p.Reset()
	replacement := create(t, p, 1)
	wg.Wait()
	if err := p.Read(1, id, 0x1000, []byte{0}); !errors.Is(err, ErrPermission) {
		t.Fatal(err)
	}
	buf := []byte{0}
	if err := p.Read(1, replacement, 0x1000, buf); err != nil || buf[0] != 1 {
		t.Fatal(err, buf)
	}
}
