// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

// Package multiport implements the firmware command state for a shared e-switch.
// Command layouts follow public Linux include/linux/mlx5/mlx5_ifc.h.
package multiport

import "encoding/binary"

const (
	Create  = 0x840
	Modify  = 0x841
	Query   = 0x842
	Destroy = 0x843
)

// Backend must establish or remove actual shared forwarding before returning
// success. A rejected transition must leave its existing forwarding unchanged.
// Calls are serialized on the owning function's event thread.
type Backend interface {
	Enable() byte
	Disable() byte
}

type State struct {
	active bool
}

func (s *State) Active() bool { return s.active }

// Reset tears down forwarding before discarding command state. In particular,
// a busy backend must not leave forwarding enabled behind an inactive state.
func (s *State) Reset(backend Backend) byte {
	if !s.active {
		return 0
	}
	if backend == nil {
		return 2
	}
	if status := backend.Disable(); status != 0 {
		return status
	}
	s.active = false
	return 0
}

// Command accepts only native-FDB multiport mode. Queue-affinity and hash LAG
// require different forwarding implementations and are deliberately rejected.
// The caller must enforce manager ownership and HCA lifecycle permissions.
func (s *State) Command(in, out []byte, backend Backend) byte {
	if len(in) < 16 || len(out) < 16 {
		return 3
	}
	op := binary.BigEndian.Uint16(in)
	if !zero(in[2:8]) {
		return 3
	}
	switch op {
	case Create:
		// Native FDB selection (bit 0), MPESW port selection (bits 21:23).
		if len(in) != 16 || in[8] != 0x80 || in[10] != 2 ||
			in[9] != 0 || !zero(in[11:]) {
			return 3
		}
		if s.active {
			return 9 // BAD_RESOURCE_STATE
		}
		if backend == nil {
			return 2 // BAD_OP: no forwarding backend, never a successful no-op.
		}
		if status := backend.Enable(); status != 0 {
			return status
		}
		s.active = true
	case Query:
		if len(in) != 16 || !zero(in[8:]) {
			return 3
		}
		clear(out[8:16])
		if s.active {
			out[8], out[10] = 0x80, 2
		}
	case Destroy:
		if len(in) != 16 || !zero(in[8:]) {
			return 3
		}
		if !s.active {
			return 9
		}
		return s.Reset(backend)
	case Modify:
		return 2 // Remap/hash modifications are not MPESW transitions.
	default:
		return 2
	}
	return 0
}

func zero(p []byte) bool {
	for _, b := range p {
		if b != 0 {
			return false
		}
	}
	return true
}
