// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package nvconfig

import "encoding/binary"

const (
	GlobalPCI    uint32 = 0x80
	GlobalPCICap uint32 = 0x81
	PFPCI        uint32 = 0x03000080
	Power        uint32 = 0x88
	PowerCap     uint32 = 0x89
)

// Wire encoders receive geometry already validated by the owning model. They
// do not allocate functions, change a BAR, activate LAG, or retain NV state.
func EncodePFPCI(sfCount uint16, logSizeKiB uint8, vectors uint16) []byte {
	b := make([]byte, 16)
	binary.BigEndian.PutUint32(b, uint32(logSizeKiB)<<24|1<<23|uint32(sfCount))
	binary.BigEndian.PutUint32(b[4:], uint32(vectors))
	return b
}
func EncodePCICapabilities(maxVFs, vectors uint16) []byte {
	b := make([]byte, 20)
	binary.BigEndian.PutUint32(b, 1<<31|1<<28|1<<26|1<<14|1<<13)
	binary.BigEndian.PutUint32(b[4:], 0x98010000|uint32(maxVFs))
	binary.BigEndian.PutUint32(b[8:], uint32(vectors)<<12)
	return b
}

// FixedPCI describes immutable, parameter-controlled hardware. Matching SETs
// are permitted only by the adapter's independent management authority.
type FixedPCI struct {
	VFs, MaxVFs, SFs, Vectors uint16
	SFLogSizeKiB              uint8
	SRIOV                     bool
}

func (p FixedPCI) Lookup(kind uint32) (FixedProfile, bool) {
	var b []byte
	write := true
	switch kind {
	case GlobalPCI:
		b = make([]byte, 12)
		binary.BigEndian.PutUint32(b, 1<<31|1<<20|1<<19)
		word := uint32(p.VFs)
		if p.SRIOV {
			word |= 1 << 31
		}
		binary.BigEndian.PutUint32(b[4:], word)
	case GlobalPCICap:
		b = EncodePCICapabilities(p.MaxVFs, p.Vectors)
		write = false
	case PFPCI, PFPCI | 1<<10:
		b = EncodePFPCI(p.SFs, p.SFLogSizeKiB, p.Vectors)
	case Power:
		// Both physical ports have preallocated resources; activation is a separate
		// protocol capability and is not implied by this allocation profile.
		b = make([]byte, 4)
		binary.BigEndian.PutUint32(b, 1<<20)
	case PowerCap:
		b = make([]byte, 4)
		binary.BigEndian.PutUint32(b, 2|1<<21)
		write = false
	default:
		return FixedProfile{}, false
	}
	return FixedProfile{Value: b, MatchingWrite: write}, true
}
