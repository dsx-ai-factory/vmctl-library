// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
// Package rdmafault is an opt-in, deterministic acceptance-test wire fault injector.
package rdmafault

import (
	"bytes"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/roce"
)

type Link interface {
	TryTransmit([]byte) bool
	TryReceive() ([]byte, bool)
}
type Counters struct{ Data, ACK, DataDropped, ACKDropped, Reordered, Duplicated uint64 }
type Injector struct {
	Link   Link
	Stats  Counters
	held   []byte
	queued [][]byte
}

func (f *Injector) flush() {
	for len(f.queued) > 0 {
		if !f.Link.TryTransmit(f.queued[0]) {
			return
		}
		f.queued[0] = nil
		f.queued = f.queued[1:]
	}
}
func (f *Injector) TryTransmit(b []byte) bool {
	f.flush()
	if len(f.queued) > 28 {
		return false
	}
	p, err := roce.Decode(b)
	if err != nil {
		return f.Link.TryTransmit(b)
	}
	if p.Opcode == roce.Ack {
		f.Stats.ACK++
		if f.Stats.ACK%13 == 0 {
			f.Stats.ACKDropped++
			return true
		}
		f.queued = append(f.queued, bytes.Clone(b))
		f.flush()
		return true
	}
	f.Stats.Data++
	if f.Stats.Data%11 == 0 {
		f.Stats.DataDropped++
		return true
	}
	if f.held == nil && f.Stats.Data%3 == 1 {
		f.held = bytes.Clone(b)
		return true
	}
	f.queued = append(f.queued, bytes.Clone(b))
	if f.held != nil {
		f.queued = append(f.queued, f.held)
		f.held = nil
		f.Stats.Reordered++
	}
	if f.Stats.Data%7 == 0 {
		f.queued = append(f.queued, bytes.Clone(b))
		f.Stats.Duplicated++
	}
	f.flush()
	return true
}
func (f *Injector) TryReceive() ([]byte, bool) { f.flush(); return f.Link.TryReceive() }
func (f *Injector) Reset()                     { f.held = nil; f.queued = nil }
