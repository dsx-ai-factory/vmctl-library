// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import "encoding/binary"

// PCCEvent carries the CX9-format payload consumed by public DOCA PCC getters.
// The queue transport owns the surrounding CQE, owner bit, event token, and
// lifetime. This encoder neither creates events nor assigns flow identities.
// Timestamp and event-specific timestamp words are nanoseconds modulo 2^32,
// unlike the microsecond user-program TIME counter.
// Specific contains the four event-specific words (TX, CNP, ACK/NACK, or RTT).
type PCCEvent struct {
	QPN, FlowTag, Sequence, Timestamp           uint32
	VHCA                                        uint16
	Type, Subtype, Port, Plane, Flags, HopLimit byte
	Specific                                    [4]uint32
}

func (e PCCEvent) Encode() ([44]byte, error) {
	var out [44]byte
	if e.QPN > 0xffffff || e.Port > 7 || e.Plane > 31 {
		return out, ErrRange
	}
	switch e.Type {
	case 2, 3, 4, 5, 6, 31:
	default:
		return out, ErrRange
	}
	binary.BigEndian.PutUint32(out[4:], uint32(e.VHCA)<<16)
	binary.BigEndian.PutUint32(out[8:], uint32(e.HopLimit)<<24|e.QPN)
	binary.BigEndian.PutUint32(out[12:], uint32(e.Flags)<<24|uint32(e.Plane)<<19|uint32(e.Port)<<16|uint32(e.Subtype)<<8|uint32(e.Type))
	binary.BigEndian.PutUint32(out[16:], e.FlowTag)
	binary.BigEndian.PutUint32(out[20:], e.Sequence)
	binary.BigEndian.PutUint32(out[24:], e.Timestamp)
	for i, value := range e.Specific {
		binary.BigEndian.PutUint32(out[28+i*4:], value)
	}
	return out, nil
}
