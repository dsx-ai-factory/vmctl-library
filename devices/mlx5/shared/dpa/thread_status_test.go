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

func TestThreadOperationalLifecycle(t *testing.T) {
	for _, tc := range []struct {
		name     string
		code     []byte
		argument uint64
		want     ThreadOperationalState
	}{
		{"reschedule", []byte{0x73, 0, 0, 0}, 0, ThreadRunning},
		{"finish", []byte{0x73, 0, 0, 0}, 1, ThreadDone},
		{"retrigger", []byte{0x73, 0, 0, 0}, 2, ThreadRunning},
		{"illegal", []byte{0xff, 0xff, 0xff, 0xff}, 0, ThreadError},
		{"processfinish", []byte{0x93, 0x08, 0x40, 0, 0x13, 0x05, 0, 0x04, 0x73, 0, 0, 0}, 0, ThreadRunning},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, _ := NewProcesses(1, 8, 1<<20, 1<<20)
			id, _ := p.Create(7)
			if err := p.BindHeap(7, id, 9, 0x100000, 65536, 12); err != nil {
				t.Fatal(err)
			}
			if err := p.Map(7, id, 0x1000, uint64(len(tc.code)), Executable, tc.code); err != nil {
				t.Fatal(err)
			}
			if err := p.Map(7, id, 0x2000, 72, Readable|Writable, nil); err != nil {
				t.Fatal(err)
			}
			state, err := p.CreateThread(7, id, ThreadCreate{7, 9, 0x1000, tc.argument, 0x2000, 0, 0}, 0x3000, 65536, 4096, 0)
			if err != nil {
				t.Fatal(err)
			}
			check := func(want ThreadOperationalState) {
				t.Helper()
				got, err := p.ThreadStatus(7, id, state)
				if err != nil || got != want {
					t.Fatal(got, err, want)
				}
			}
			check(ThreadInit)
			if _, err := p.ThreadStatus(8, id, state); err != ErrPermission {
				t.Fatal(err)
			}
			if err := p.StartThread(7, id, state, nil); err != nil {
				t.Fatal(err)
			}
			check(ThreadRunning)
			canceled, cancel := context.WithCancel(context.Background())
			cancel()
			if err := p.Run(canceled, 7, id, state, 4); err != context.Canceled {
				t.Fatal(err)
			}
			check(ThreadRunning)
			err = p.Run(context.Background(), 7, id, state, 4)
			if err == nil {
				t.Fatal("expected thread stop or fault")
			}
			check(tc.want)
			out := bytes.Repeat([]byte{0xa5}, 144)
			if err := p.QueryThread(8, id, state, 22, out); err != ErrPermission || !bytes.Equal(out, bytes.Repeat([]byte{0xa5}, 144)) {
				t.Fatal("foreign query modified response", err)
			}
			if err := p.QueryThread(7, id, state, 22, out[:143]); err != ErrRange {
				t.Fatal("short query", err)
			}
			if err := p.QueryThread(7, id, state, 22, out); err != nil || out[59] != byte(tc.want) || out[58] != 1 || binary.BigEndian.Uint16(out[68:]) != 22 || binary.BigEndian.Uint64(out[48:]) != tc.argument {
				t.Fatal("execution query", err, out)
			}

			if tc.want == ThreadError || tc.want == ThreadDone || tc.name == "processfinish" {
				if scheduled, err := p.NotifyThread(7, id, state); scheduled || err != ErrClosed {
					t.Fatal("terminal thread woke", scheduled, err)
				}
			}
			if tc.want == ThreadError {
				if status, exited, err := p.Status(7, id); err != nil || status != 1 || exited {
					t.Fatal("process fault status", status, exited, err)
				}
				var trap *Trap
				if !errors.As(err, &trap) {
					t.Fatal(err)
				}
				retired, pc := state.Retired, state.PC
				if again := p.Run(context.Background(), 7, id, state, 4); again != err || state.Retired != retired || state.PC != pc {
					t.Fatal("faulted thread resumed", again)
				}
				if err := p.TriggerThread(7, id, state); err != ErrClosed {
					t.Fatal(err)
				}
			}
			if err := p.DestroyThread(7, id, state); err != nil {
				t.Fatal(err)
			}
			if _, err := p.ThreadStatus(7, id, state); err != ErrClosed {
				t.Fatal(err)
			}
		})
	}
}
