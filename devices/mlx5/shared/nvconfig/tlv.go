// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package nvconfig

import "encoding/binary"

// TLV is a bounded MNVDA envelope. Metadata never authenticates a caller;
// models retain permissions, supported values, persistence and reset behavior.
type TLV struct {
	Header, Kind, Access uint32
	Value                []byte
}

func DecodeTLV(data []byte) (TLV, bool) {
	if len(data) < 12 {
		return TLV{}, false
	}
	header := binary.BigEndian.Uint32(data)
	length, access := int(header&0x1ff), (header>>22)&3
	const metadata = uint32(0x1ff | 7<<9 | 31<<16 | 3<<22 | 1<<24 | 1<<25)
	if header & ^metadata != 0 || length < 4 || length > 256 || length%4 != 0 || 12+length > len(data) || access > 2 || binary.BigEndian.Uint32(data[8:12]) != 0 {
		return TLV{}, false
	}
	return TLV{header, binary.BigEndian.Uint32(data[4:8]), access, data[12 : 12+length]}, true
}
func (t TLV) Reply(data, value []byte) bool {
	if len(value) == 0 || len(value)%4 != 0 || len(value) > len(t.Value) || len(data) < 12+len(value) {
		return false
	}
	binary.BigEndian.PutUint32(data, t.Header&^0x1ff|uint32(len(value)))
	clear(data[12:])
	copy(data[12:], value)
	return true
}
