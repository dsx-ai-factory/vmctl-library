// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import (
	"context"
	"testing"
)

func TestUARExtensionSelectionAndRevocation(t *testing.T) {
	p := processes(t)
	id, err := p.Create(7)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Map(7, id, 0, 4, Executable, []byte{0x73, 0, 0, 0}); err != nil {
		t.Fatal(err)
	}
	if err := p.BindUARExtension(8, id, 9, 123); err != ErrPermission {
		t.Fatal(err)
	}
	if err := p.BindUARExtension(7, id, 9, 123); err != nil {
		t.Fatal(err)
	}
	if err := p.BindUARExtension(7, id, 9, 123); err != ErrRange {
		t.Fatal(err)
	}
	call := func(index, token uint64) *Thread {
		state := &Thread{}
		state.X[17] = 5
		state.X[10] = index
		state.X[11] = token
		if err := p.Run(context.Background(), 7, id, state, 1); err != nil {
			t.Fatal(err)
		}
		if state.PC != 4 || state.Retired != 1 {
			t.Fatal(state)
		}
		return state
	}
	for _, args := range [][2]uint64{{8, 123}, {9, 124}, {65545, 123}} {
		state := call(args[0], args[1])
		if state.X[10] != 0 || state.HasSelectedUAR {
			t.Fatal(state)
		}
	}
	state := call(9, 123)
	if state.X[10] != 1 {
		t.Fatal(state)
	}
	if got, err := p.SelectedUARExtension(7, id, state); err != nil || got != 9 {
		t.Fatal(got, err)
	}
	if err := p.UnbindUARExtension(7, id, 9); err != nil {
		t.Fatal(err)
	}
	if _, err := p.SelectedUARExtension(7, id, state); err != ErrPermission {
		t.Fatal(err)
	}
	if err := p.BindUARExtension(7, id, 9, 123); err != nil {
		t.Fatal(err)
	}
	if _, err := p.SelectedUARExtension(7, id, state); err != ErrPermission {
		t.Fatal("stale selection revived", err)
	}
	state = call(9, 123)
	p.Reset()
	if _, err := p.SelectedUARExtension(7, id, state); err != ErrPermission {
		t.Fatal(err)
	}
}

func TestRescheduledUARSelectionStillChecksRevocation(t *testing.T) {
	for _, revoke := range []bool{false, true} {
		p := processes(t)
		id, err := p.Create(7)
		if err != nil {
			t.Fatal(err)
		}
		if err := p.Map(7, id, 0, 4, Executable, []byte{0x73, 0, 0, 0}); err != nil {
			t.Fatal(err)
		}
		if err := p.BindUARExtension(7, id, 9, 123); err != nil {
			t.Fatal(err)
		}
		state := &Thread{}
		state.X[17], state.X[10], state.X[11] = 5, 9, 123
		if err := p.Run(context.Background(), 7, id, state, 1); err != nil {
			t.Fatal(err)
		}
		state.PC = 0
		state.X[17], state.X[10] = 0, 0
		if _, ok := p.Run(context.Background(), 7, id, state, 1).(*ThreadStop); !ok {
			t.Fatal("did not reschedule")
		}
		if revoke {
			if err := p.UnbindUARExtension(7, id, 9); err != nil {
				t.Fatal(err)
			}
			if err := p.BindUARExtension(7, id, 9, 123); err != nil {
				t.Fatal(err)
			}
		}
		if err := p.TriggerThread(7, id, state); err != nil {
			t.Fatal(err)
		}
		got, err := p.SelectedUARExtension(7, id, state)
		if revoke {
			if err != ErrPermission {
				t.Fatal("revoked selection revived", got, err)
			}
		} else if err != nil || got != 9 {
			t.Fatal("selection lost", got, err)
		}
	}
}
