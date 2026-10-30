// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package transport

import (
	"encoding/binary"
	"fmt"
	"slices"
)

// Header layouts/opcodes follow Linux v6.12 include/rdma/ib_pack.h and
// drivers/infiniband/sw/rxe/rxe_hdr.h. This virtual-cable encoding carries LRH,
// BTH and transport headers, but no physical VCRC/ICRC. It is not a physical IB
// wire format or RoCE packet. The authenticated peer envelope supplies framing.
const (
	OpSendFirst          uint8 = 0x00
	OpSendMiddle         uint8 = 0x01
	OpSendLast           uint8 = 0x02
	OpSendOnly           uint8 = 0x04
	OpWriteFirst         uint8 = 0x06
	OpWriteMiddle        uint8 = 0x07
	OpWriteLast          uint8 = 0x08
	OpWriteOnly          uint8 = 0x0a
	OpReadRequest        uint8 = 0x0c
	OpReadResponseFirst  uint8 = 0x0d
	OpReadResponseMiddle uint8 = 0x0e
	OpReadResponseLast   uint8 = 0x0f
	OpReadResponseOnly   uint8 = 0x10
	OpACK                uint8 = 0x11
	OpUDSendOnly         uint8 = 0x64
)

const (
	AckOK        uint8 = 0x1f // ACK with unlimited receive credits.
	AckRNR       uint8 = 0x20
	AckSequence  uint8 = 0x60
	AckInvalid   uint8 = 0x61
	AckAccess    uint8 = 0x62
	AckOperation uint8 = 0x63
)

type Packet struct {
	// These adapter-owned fields belong to the authenticated virtual-cable
	// envelope, not the IB header. Marshal/Parse intentionally omit them.
	SourceGeneration      uint64
	DestinationGeneration uint64
	SourceSMA             bool
	Local                 bool
	Opcode                uint8
	SourceLID             uint16
	DestinationLID        uint16
	DestinationQPN        uint32
	SourceQPN             uint32 // DETH only; connected source is determined by QP context.
	PSN                   uint32
	PKey                  uint16
	QKey                  uint32
	AckRequest            bool
	Solicited             bool
	RemoteAddress         uint64
	RemoteKey             uint32
	Length                uint32
	Syndrome              uint8
	MSN                   uint32
	Payload               []byte
}

func headerFlags(op uint8) (reth, deth, aeth bool, err error) {
	switch op {
	case OpSendFirst, OpSendMiddle, OpSendLast, OpSendOnly, OpWriteMiddle, OpWriteLast, OpReadResponseMiddle:
	case OpWriteFirst, OpWriteOnly, OpReadRequest:
		reth = true
	case OpReadResponseFirst, OpReadResponseLast, OpReadResponseOnly, OpACK:
		aeth = true
	case OpUDSendOnly:
		deth = true
	default:
		err = failure(0, "unsupported InfiniBand packet opcode", fmt.Errorf("opcode %#x", op))
	}
	return
}

// Marshal encodes one packet. Payloads are bounded by the maximum IB MTU.
func Marshal(p Packet) ([]byte, error) {
	reth, deth, aeth, err := headerFlags(p.Opcode)
	if err != nil {
		return nil, err
	}
	if p.DestinationQPN > PSNMask || p.SourceQPN > PSNMask || p.PSN > PSNMask || p.MSN > PSNMask || len(p.Payload) > 4096 {
		return nil, failure(p.DestinationQPN, "InfiniBand packet field exceeds its limit", nil)
	}
	if (p.Opcode == OpReadRequest || p.Opcode == OpACK) && len(p.Payload) != 0 {
		return nil, failure(p.DestinationQPN, "InfiniBand control packet has an unexpected payload", nil)
	}
	size := 20
	if reth {
		size += 16
	}
	if deth {
		size += 8
	}
	if aeth {
		size += 4
	}
	pad := (-len(p.Payload)) & 3
	b := make([]byte, size+len(p.Payload)+pad)
	b[1] = 2 // LRH next-header: BTH, no GRH.
	binary.BigEndian.PutUint16(b[2:4], p.DestinationLID)
	binary.BigEndian.PutUint16(b[4:6], uint16(len(b)/4))
	binary.BigEndian.PutUint16(b[6:8], p.SourceLID)
	b[8], b[9] = p.Opcode, byte(pad<<4)
	if p.Solicited {
		b[9] |= 0x80
	}
	binary.BigEndian.PutUint16(b[10:12], p.PKey)
	binary.BigEndian.PutUint32(b[12:16], p.DestinationQPN)
	binary.BigEndian.PutUint32(b[16:20], p.PSN)
	if p.AckRequest {
		b[16] |= 0x80
	}
	i := 20
	if reth {
		binary.BigEndian.PutUint64(b[i:i+8], p.RemoteAddress)
		binary.BigEndian.PutUint32(b[i+8:i+12], p.RemoteKey)
		binary.BigEndian.PutUint32(b[i+12:i+16], p.Length)
		i += 16
	}
	if deth {
		binary.BigEndian.PutUint32(b[i:i+4], p.QKey)
		binary.BigEndian.PutUint32(b[i+4:i+8], p.SourceQPN)
		i += 8
	}
	if aeth {
		binary.BigEndian.PutUint32(b[i:i+4], uint32(p.Syndrome)<<24|p.MSN)
		i += 4
	}
	copy(b[i:], p.Payload)
	return b, nil
}

// Parse validates framing and returns an owned packet; it never aliases data.
func Parse(b []byte) (Packet, error) {
	var p Packet
	if len(b) < 20 || len(b) > 4140 || len(b)%4 != 0 {
		return p, failure(0, "invalid InfiniBand packet length", fmt.Errorf("received %d bytes", len(b)))
	}
	if b[0] != 0 || b[1] != 2 || binary.BigEndian.Uint16(b[4:6]) != uint16(len(b)/4) || b[9]&0x0f != 0 || b[12] != 0 || b[16]&0x7f != 0 {
		return p, failure(0, "invalid InfiniBand packet header", nil)
	}
	p.Opcode = b[8]
	reth, deth, aeth, err := headerFlags(p.Opcode)
	if err != nil {
		return p, err
	}
	i := 20
	if reth {
		i += 16
	}
	if deth {
		i += 8
	}
	if aeth {
		i += 4
	}
	pad := int(b[9] >> 4 & 3)
	if i+pad > len(b) || len(b)-i-pad > 4096 {
		return p, failure(0, "truncated InfiniBand transport header", nil)
	}
	p.SourceLID, p.DestinationLID = binary.BigEndian.Uint16(b[6:8]), binary.BigEndian.Uint16(b[2:4])
	p.DestinationQPN = binary.BigEndian.Uint32(b[12:16])
	p.PSN = binary.BigEndian.Uint32(b[16:20]) & PSNMask
	p.PKey = binary.BigEndian.Uint16(b[10:12])
	p.AckRequest, p.Solicited = b[16]&0x80 != 0, b[9]&0x80 != 0
	i = 20
	if reth {
		p.RemoteAddress = binary.BigEndian.Uint64(b[i : i+8])
		p.RemoteKey = binary.BigEndian.Uint32(b[i+8 : i+12])
		p.Length = binary.BigEndian.Uint32(b[i+12 : i+16])
		i += 16
	}
	if deth {
		p.QKey = binary.BigEndian.Uint32(b[i : i+4])
		if b[i+4] != 0 {
			return Packet{}, failure(p.DestinationQPN, "invalid UD source queue pair", nil)
		}
		p.SourceQPN = binary.BigEndian.Uint32(b[i+4 : i+8])
		i += 8
	}
	if aeth {
		p.Syndrome = b[i]
		p.MSN = binary.BigEndian.Uint32(b[i:i+4]) & PSNMask
		i += 4
	}
	if (p.Opcode == OpReadRequest || p.Opcode == OpACK) && len(b)-pad != i {
		return Packet{}, failure(p.DestinationQPN, "InfiniBand control packet has an unexpected payload", nil)
	}
	for _, v := range b[len(b)-pad:] {
		if v != 0 {
			return Packet{}, failure(p.DestinationQPN, "invalid InfiniBand packet padding", nil)
		}
	}
	p.Payload = slices.Clone(b[i : len(b)-pad])
	return p, nil
}
