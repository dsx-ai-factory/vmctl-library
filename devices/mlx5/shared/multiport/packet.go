// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package multiport

import (
	"encoding/binary"
	"github.com/NVIDIA/vmctl/pkg/device"
)

const PacketHeader = 128
const ManagerPacket byte = 1
const FDBPacket byte = 2
const VportPacket byte = 3
const MaxHops = 8

var _ [device.MaxMessageSize - wireHeader - PacketHeader - maxFrame]byte

// Packet carries the non-Ethernet steering state between sibling managers.
// Frame is borrowed; the receiver must finish using it before returning.
type Packet struct {
	Destination                          uint16
	RootToken                            uint64
	Kind, Hops                           byte
	TagSet, FDBRX, FDBTX                 bool
	Table, FlowTag, RegisterA, RegisterB uint32
	Misc                                 [64]byte
	Metadata                             [32]byte
	Frame                                []byte
}

func (p Packet) Encode(dst []byte) ([]byte, bool) {
	if p.FDBRX && p.FDBTX || p.Kind != ManagerPacket && p.Kind != FDBPacket && p.Kind != VportPacket || p.Hops == 0 || p.Hops > MaxHops || len(p.Frame) < 14 || len(p.Frame) > maxFrame || !p.validDestination() {
		return nil, false
	}
	n := PacketHeader + len(p.Frame)
	if cap(dst) < n {
		dst = make([]byte, n)
	} else {
		dst = dst[:n]
		clear(dst[:PacketHeader])
	}
	dst[0], dst[1] = p.Kind, p.Hops
	if p.TagSet {
		dst[2] |= 1
	}
	if p.FDBRX {
		dst[2] |= 2
	}
	if p.FDBTX {
		dst[2] |= 4
	}
	binary.BigEndian.PutUint32(dst[4:8], p.Table)
	binary.BigEndian.PutUint32(dst[8:12], p.FlowTag)
	binary.BigEndian.PutUint32(dst[12:16], p.RegisterA)
	binary.BigEndian.PutUint32(dst[16:20], p.RegisterB)
	binary.BigEndian.PutUint64(dst[20:28], p.RootToken)
	binary.BigEndian.PutUint16(dst[28:30], p.Destination)
	copy(dst[32:96], p.Misc[:])
	copy(dst[96:128], p.Metadata[:])
	copy(dst[128:], p.Frame)
	return dst, true
}

func DecodePacket(src []byte) (Packet, bool) {
	var p Packet
	if len(src) < PacketHeader+14 || len(src) > PacketHeader+maxFrame || src[0] != ManagerPacket && src[0] != FDBPacket && src[0] != VportPacket || src[1] == 0 || src[1] > MaxHops || src[2]&^byte(7) != 0 || src[3] != 0 || !zero(src[30:32]) {
		return p, false
	}
	p.Kind, p.Hops, p.TagSet, p.FDBRX = src[0], src[1], src[2]&1 != 0, src[2]&2 != 0
	p.FDBTX = src[2]&4 != 0
	if p.FDBRX && p.FDBTX {
		return Packet{}, false
	}
	p.RootToken = binary.BigEndian.Uint64(src[20:28])
	p.Table = binary.BigEndian.Uint32(src[4:8])
	p.Destination = binary.BigEndian.Uint16(src[28:30])
	p.FlowTag = binary.BigEndian.Uint32(src[8:12])
	p.RegisterA = binary.BigEndian.Uint32(src[12:16])
	p.RegisterB = binary.BigEndian.Uint32(src[16:20])
	if !p.validDestination() {
		return Packet{}, false
	}
	copy(p.Misc[:], src[32:96])
	copy(p.Metadata[:], src[96:128])
	p.Frame = src[128:]
	return p, true
}

func (p Packet) validDestination() bool {
	switch p.Kind {
	case ManagerPacket:
		return p.Table == 0 && p.RootToken == 0 && p.Destination == 0
	case FDBPacket:
		return p.Table != 0 && p.RootToken != 0 && p.Destination == 0
	case VportPacket:
		return p.Table == 0 && p.RootToken == 0 && p.Destination < 0xfffe
	}
	return false
}
