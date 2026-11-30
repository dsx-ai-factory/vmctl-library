// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import (
	"context"
	"errors"
	"testing"
)

func TestThreadStopAndTrigger(t *testing.T) {
	for _, reason := range []ThreadStopReason{ThreadWaiting, ThreadFinished, ThreadRetrigger} {
		p, _ := NewProcesses(2, 4, 4096, 8192)
		id, _ := p.Create(7)
		other, _ := p.Create(7)
		if err := p.Map(7, id, 0x1000, 8, Readable|Executable, []byte{0x73, 0, 0, 0, 0x93, 0x82, 0x12, 0}); err != nil {
			t.Fatal(err)
		}
		thread := Thread{PC: 0x1000}
		thread.X[10] = uint64(reason)
		var stop *ThreadStop
		err := p.Run(context.Background(), 7, id, &thread, 100)
		if !errors.As(err, &stop) || stop.Reason != reason || thread.Retired != 1 || thread.X[5] != 0 {
			t.Fatal(err, thread)
		}
		if status, exited, err := p.Status(7, id); err != nil || exited || status != 0 {
			t.Fatal(status, exited, err)
		}
		// A repeated Run must not fall through into the next public function.
		err = p.Run(context.Background(), 7, id, &thread, 100)
		if !errors.As(err, &stop) || thread.Retired != 1 {
			t.Fatal(err, thread.Retired)
		}
		if err := p.TriggerThread(8, id, &thread); err != ErrPermission {
			t.Fatal(err)
		}
		if err := p.TriggerThread(7, other, &thread); err != ErrPermission {
			t.Fatal(err)
		}
		if err := p.Run(context.Background(), 7, other, &thread, 1); err != ErrPermission {
			t.Fatal(err)
		}
		err = p.TriggerThread(7, id, &thread)
		if reason == ThreadFinished {
			if err != ErrClosed {
				t.Fatal(err)
			}
			continue
		}
		if err != nil || thread.PC != 0x1000 {
			t.Fatal(err, thread.PC)
		}
		err = p.Run(context.Background(), 7, id, &thread, 100)
		if !errors.As(err, &stop) || thread.Retired != 2 {
			t.Fatal(err, thread.Retired)
		}
		p.Reset()
		if err := p.TriggerThread(7, id, &thread); err != ErrPermission {
			t.Fatal(err)
		}
	}
}
