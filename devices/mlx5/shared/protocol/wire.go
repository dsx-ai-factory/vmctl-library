// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package protocol

// Wire fields are numbered from the most significant bit of the first byte.
// Layout names are internal constants, never supplied by guest requests.
func Lookup(layout, name string) Field {
	f, ok := wireLayouts[layout].fields[name]
	if !ok {
		panic("unknown mlx5 wire Lookup: " + layout + "." + name)
	}
	return f
}

func Get(b []byte, layout, name string) uint64 {
	return GetField(b, Lookup(layout, name))
}

// GetField is Get's implementation, taking an already-resolved Lookup instead
// of a (layout, name) pair to look up. Hot call sites that always reference
// the same Lookup resolve it once, at package init, instead of on every call.
func GetField(b []byte, f Field) uint64 {
	if f.Width > 64 || f.Offset+f.Width > len(b)*8 {
		return 0
	}
	// Byte-aligned fields (most wide fields: addresses, counters, IDs) read
	// as plain big-endian bytes instead of bit by bit. Narrow, unaligned
	// fields (single-bit flags, nibbles) keep the bit loop; it is cheap at
	// that width and byte-aligning it would gain nothing.
	if f.Offset%8 == 0 && f.Width%8 == 0 {
		start := f.Offset / 8
		n := f.Width / 8
		var value uint64
		for i := 0; i < n; i++ {
			value = value<<8 | uint64(b[start+i])
		}
		return value
	}
	var value uint64
	for bit := f.Offset; bit < f.Offset+f.Width; bit++ {
		value = value<<1 | uint64((b[bit/8]>>uint(7-bit%8))&1)
	}
	return value
}

// Get32 is for protocol identifiers whose declared width is at most 32 bits.
func Get32(b []byte, layout, name string) uint32 {
	return Get32Field(b, Lookup32(layout, name))
}

// Lookup32 resolves a Lookup for use with Get32Field, checking once that its
// declared width fits a 32-bit identifier instead of on every Get32 call.
func Lookup32(layout, name string) Field {
	f := Lookup(layout, name)
	if f.Width > 32 {
		panic("mlx5 Lookup exceeds a 32-bit identifier: " + layout + "." + name)
	}
	return f
}

// Get32Field is Get32's implementation for an already-resolved Lookup. The
// width check happens once, where the Lookup is resolved, not on every call.
func Get32Field(b []byte, f Field) uint32 {
	return uint32(GetField(b, f) & 0xffffffff)
}

func Set(b []byte, layout, name string, value uint64) {
	SetField(b, Lookup(layout, name), value)
}

// SetField is Set's implementation, taking an already-resolved Lookup instead
// of a (layout, name) pair to look up.
func SetField(b []byte, f Field, value uint64) {
	if f.Width > 64 || f.Offset+f.Width > len(b)*8 {
		panic("mlx5 output buffer cannot hold Lookup")
	}
	if f.Offset%8 == 0 && f.Width%8 == 0 {
		start := f.Offset / 8
		n := f.Width / 8
		for i := 0; i < n; i++ {
			b[start+i] = byte(value >> uint(8*(n-1-i))) // #nosec G115 -- extracting one byte of value; truncation is the intended operation, not an overflow.
		}
		return
	}
	for i := 0; i < f.Width; i++ {
		bit := f.Offset + i
		mask := byte(1 << uint(7-bit%8))
		b[bit/8] = b[bit/8]&^mask | byte((value>>uint(f.Width-1-i))&1)*mask
	}
}

func Section(b []byte, layout, name string) []byte {
	return SectionField(b, Lookup(layout, name))
}

// SectionField selects a section using an already-resolved field descriptor.
func SectionField(b []byte, f Field) []byte {
	start := f.Offset / 8
	end := len(b)
	if f.Width != 0 {
		end = start + f.Width/8
	}
	if start > len(b) || end > len(b) {
		return nil
	}
	return b[start:end]
}

// Size returns a protocol layout size in bytes. Unknown names are programming errors.
func Size(layout string) int {
	l, ok := wireLayouts[layout]
	if !ok {
		panic("unknown mlx5 wire layout: " + layout)
	}
	return l.size
}
