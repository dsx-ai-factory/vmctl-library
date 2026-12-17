// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package steering

import "encoding/binary"

// MetadataAction is a firmware SET/COPY operation on C0..C7. Offsets address
// the mlx5 512-byte match vector, not guest memory or Ethernet payload.
type MetadataAction struct {
	Mask, Value                   uint32
	Destination, Source           int
	SourceShift, DestinationShift uint32
	Copy                          bool
}

func (a MetadataAction) Apply(match *[512]byte) {
	value := a.Value
	if a.Copy {
		value = (binary.BigEndian.Uint32(match[a.Source:a.Source+4]) >> a.SourceShift) << a.DestinationShift & a.Mask
	}
	old := binary.BigEndian.Uint32(match[a.Destination : a.Destination+4])
	binary.BigEndian.PutUint32(match[a.Destination:a.Destination+4], old&^a.Mask|value)
}
func MetadataRegister(field uint16) (int, bool) {
	if field < 0x51 || field > 0x58 {
		return 0, false
	}
	return 236 - 4*int(field-0x51), true
}
func ParseMetadataAction(a []byte) (MetadataAction, bool) {
	var result MetadataAction
	if len(a) != 8 || a[2]&0xe0 != 0 || a[3]&0xe0 != 0 {
		return result, false
	}
	n := uint32(a[3])
	if n == 0 {
		n = 32
	}
	offset := uint32(a[2])
	if offset+n > 32 {
		return result, false
	}
	at, ok := MetadataRegister(binary.BigEndian.Uint16(a[:2]) & 0xfff)
	if !ok {
		return result, false
	}
	mask := ^uint32(0) >> (32 - n)
	switch a[0] >> 4 {
	case 1:
		result = MetadataAction{Mask: mask << offset, Value: (binary.BigEndian.Uint32(a[4:]) & mask) << offset, Destination: at}
	case 3:
		dst, valid := MetadataRegister(binary.BigEndian.Uint16(a[4:6]))
		dstoff := uint32(a[6])
		if !valid || a[6]&0xe0 != 0 || a[7] != 0 || dstoff+n > 32 {
			return result, false
		}
		result = MetadataAction{Mask: mask << dstoff, Destination: dst, Source: at, SourceShift: offset, DestinationShift: dstoff, Copy: true}
	default:
		return result, false
	}
	return result, true
}
