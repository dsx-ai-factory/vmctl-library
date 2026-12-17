// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import (
	"context"
	"errors"
	"testing"
)

func TestProcessExitFencesAllThreadsAndResources(t *testing.T) {
	for _, status := range []byte{0, 0x40, 0x42, 0x80, 0xff} {
		p := processes(t)
		id, err := p.Create(7)
		if err != nil {
			t.Fatal(err)
		}
		if err := p.Map(7, id, 0, 4, Readable|Executable, []byte{0x73, 0, 0, 0}); err != nil {
			t.Fatal(err)
		}
		if err := p.BindUARExtension(7, id, 1, 1); err != nil {
			t.Fatal(err)
		}
		if s, ended, err := p.Status(7, id); err != nil || s != 0 || ended {
			t.Fatal(s, ended, err)
		}
		state := Thread{}
		state.X[17] = 4
		state.X[10] = uint64(status)
		err = p.Run(context.Background(), 7, id, &state, 1)
		var exit *ProcessExit
		if !errors.As(err, &exit) || exit.Status != status || state.Retired != 1 || state.PC != 4 {
			t.Fatal(err, state)
		}
		if s, ended, err := p.Status(7, id); err != nil || s != status || !ended {
			t.Fatal(s, ended, err)
		}
		other := Thread{}
		if err := p.Run(context.Background(), 7, id, &other, 1); !errors.As(err, &exit) || other.Retired != 0 {
			t.Fatal(err, other)
		}
		if _, _, err := p.Status(8, id); err != ErrPermission {
			t.Fatal(err)
		}
		if err := p.Read(7, id, 0, make([]byte, 4)); err != ErrClosed {
			t.Fatal(err)
		}
		if err := p.BindUARExtension(7, id, 1, 1); err != ErrClosed {
			t.Fatal(err)
		}
		if err := p.Destroy(7, id); err != nil {
			t.Fatal(err)
		}
		if _, _, err := p.Status(7, id); err != ErrPermission {
			t.Fatal(err)
		}
	}
}
