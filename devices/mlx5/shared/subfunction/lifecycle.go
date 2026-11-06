// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: Apache-2.0

// Package subfunction implements mlx5 SF wire validation and lifecycle rules.
// Device adapters own children, DMA, PCI apertures, forwarding and event delivery.
package subfunction

import "encoding/binary"

const (
	Alloc   = 0x113
	Dealloc = 0x114
	Query   = 0xb0d
	Modify  = 0xb0e
)

const (
	Invalid byte = iota
	Allocated
	Active
	InUse
	Teardown
)

type Request struct {
	Op       uint16
	Function uint16
	Fields   uint32
	Armed    bool
	Number   uint32
}

// Decode validates the complete command before any device state is changed.
// Status values are mlx5 firmware status bytes, not transport failures.
func Decode(op uint16, in []byte, outputSize int) (Request, byte) {
	r := Request{Op: op}
	inSize, outSize := 16, 16
	switch op {
	case Alloc, Dealloc:
	case Query:
		outSize = 32
	case Modify:
		inSize = 32
	default:
		return r, 2
	}
	if len(in) != inSize {
		return r, 0x50
	}
	if outputSize < outSize {
		return r, 0x51
	}
	r.Function = binary.BigEndian.Uint16(in[10:12])
	if !zero(in[2:10]) {
		return r, 3
	}
	if op != Modify {
		if !zero(in[12:]) {
			return r, 3
		}
		return r, 0
	}
	r.Fields = binary.BigEndian.Uint32(in[12:16])
	r.Armed = in[16]&0x80 != 0
	r.Number = binary.BigEndian.Uint32(in[20:24])
	if r.Fields == 0 || r.Fields&^uint32(3) != 0 || in[16]&0x7f != 0 || !zero(in[17:20]) || !zero(in[24:]) {
		return r, 3
	}
	return r, 0
}

func zero(b []byte) bool {
	for _, v := range b {
		if v != 0 {
			return false
		}
	}
	return true
}

// State is local to one adapter-owned function. Events are acknowledged only
// after the adapter successfully publishes them; failed DMA leaves them latched.
type State struct {
	Value          byte
	Armed, Changed bool
	Number         uint32
}

func (s *State) Set(value byte) bool {
	if s.Value == value {
		return false
	}
	s.Value = value
	s.Changed = true
	return true
}
func (s *State) ApplyModify(r Request, duplicate bool) byte {
	if r.Fields&2 != 0 {
		if s.Value != Allocated {
			return 4
		}
		if duplicate {
			return 3
		}
	}
	if r.Fields&2 != 0 {
		s.Number = r.Number
	}
	if r.Fields&1 != 0 {
		s.Armed = r.Armed
	}
	return 0
}
func (s *State) WriteQuery(out []byte) {
	if s.Armed {
		out[16] = 0x80
	}
	out[17] = s.Value
	binary.BigEndian.PutUint32(out[20:24], s.Number)
	s.Changed = false
}
func (s State) Control(enable bool) (byte, byte) {
	if enable {
		if s.Value != Allocated {
			return s.Value, 4
		}
		return Active, 0
	}
	switch s.Value {
	case Active:
		return Allocated, 0
	case InUse:
		return Teardown, 0
	default:
		return s.Value, 4
	}
}
func (s State) Driver(enable bool) (byte, byte) {
	if enable {
		if s.Value != Active {
			return s.Value, 4
		}
		return InUse, 0
	}
	switch s.Value {
	case InUse:
		return Active, 0
	case Teardown:
		return Allocated, 0
	default:
		return s.Value, 4
	}
}
func (s State) Event(function uint16) ([32]byte, bool) {
	var data [32]byte
	binary.BigEndian.PutUint16(data[2:4], function)
	return data, s.Armed && s.Changed
}
func (s *State) AckEvent() { s.Armed = false; s.Changed = false }

// Index excludes aperture padding and prevents underflow before BAR dispatch.
func Index(function, base uint16, count int) (int, bool) {
	n := int(function) - int(base)
	return n, n >= 0 && n < count
}
func MAC(parent [6]byte, function uint16) [6]byte {
	carry := uint32(function)
	for i := len(parent) - 1; i > 0; i-- {
		carry += uint32(parent[i])
		parent[i] = byte(carry & 255)
		carry >>= 8
	}
	parent[0] = (parent[0] | 2) & 0xfe
	return parent
}

type InitSegment struct{ Revision, CommandHigh, CommandLow, Initializing uint32 }
