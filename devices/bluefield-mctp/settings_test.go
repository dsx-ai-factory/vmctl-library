// SPDX-License-Identifier: MIT
// Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
package main

import "testing"

func TestSettingsRegister(t *testing.T) {
	p := settingsPort{writes: make(chan byte, 1)}
	for _, invalid := range [][]byte{{1}, {2, 0}, {1, 4}, {1, 3, 0}} {
		p.Start(false)
		for _, b := range invalid {
			p.Write(b)
		}
		p.Stop()
		if len(p.writes) != 0 {
			t.Fatalf("staged malformed write %v", invalid)
		}
	}
	p.Start(false)
	if !p.Write(1) || !p.Write(2) {
		t.Fatal("valid staging request rejected")
	}
	p.Stop()
	if len(p.writes) != 1 || <-p.writes != 2 {
		t.Fatal("staging request lost")
	}
	p.view.Store(1 | 2<<8 | 1<<16)
	p.Start(true)
	for _, want := range []byte{1, 1, 2, 1, 0xe1, 0} {
		if got := p.Read(); got != want {
			t.Fatalf("register returned %d, want %d", got, want)
		}
	}
}

func TestEraseRegister(t *testing.T) {
	p := settingsPort{requests: make(chan string, 1)}
	for _, frame := range [][]byte{{2}, {2, 33}, {2, 2, '1'}, {2, 1, '1', '2'}} {
		p.Start(false)
		for _, b := range frame {
			p.Write(b)
		}
		p.Stop()
		if len(p.requests) != 0 {
			t.Fatalf("accepted incomplete or oversized request %v", frame)
		}
	}
	for _, value := range []string{"1", "yes", ""} {
		p.Start(false)
		for _, b := range append([]byte{2, byte(len(value))}, value...) {
			if !p.Write(b) {
				t.Fatalf("rejected %q", value)
			}
		}
		p.Stop()
		select {
		case got := <-p.requests:
			if got != value {
				t.Fatalf("received %q, want %q", got, value)
			}
		default:
			t.Fatal("missing request")
		}
	}
}
