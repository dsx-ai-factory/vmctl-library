// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import "encoding/binary"

// SendQPCreate is the public FlexIO RC/UC zero-RQ DPA queue form used by its
// logger. IDs remain untrusted until the adapter validates owned resources.
type SendQPCreate struct {
	Owner                                                  uint16
	PD, UAR, SendCQ, ReceiveCQ, RingMemory, DoorbellMemory uint32
	RingOffset, DoorbellOffset                             uint64
	LogSize                                                uint
	SendDoorbellMode                                       byte
}

func DecodeSendQPCreate(in []byte, outputSize int) (SendQPCreate, byte) {
	return decodeLocalQPCreate(in, outputSize, false)
}

// DecodeReceiveQPCreate decodes the matching host RC/UC receive-only QP: no SQ,
// ordinary 16-byte receive WQEs and UMEM-backed ring and doorbell.
func DecodeReceiveQPCreate(in []byte, outputSize int) (SendQPCreate, byte) {
	return decodeLocalQPCreate(in, outputSize, true)
}

func decodeLocalQPCreate(in []byte, outputSize int, receive bool) (SendQPCreate, byte) {
	fail := func(s byte) (SendQPCreate, byte) { return SendQPCreate{}, s }
	if len(in) != 272 {
		return fail(0x50)
	}
	if outputSize < 16 {
		return fail(0x51)
	}
	if binary.BigEndian.Uint16(in) != 0x500 || in[25] > 1 {
		return fail(2)
	}
	r := SendQPCreate{Owner: binary.BigEndian.Uint16(in[2:]), PD: binary.BigEndian.Uint32(in[28:]), UAR: binary.BigEndian.Uint32(in[36:]), SendCQ: binary.BigEndian.Uint32(in[148:]), ReceiveCQ: binary.BigEndian.Uint32(in[180:]), RingMemory: binary.BigEndian.Uint32(in[264:]), DoorbellMemory: binary.BigEndian.Uint32(in[252:]), RingOffset: binary.BigEndian.Uint64(in[256:]), DoorbellOffset: binary.BigEndian.Uint64(in[184:]), LogSize: uint(in[34] >> 3 & 15)}
	r.SendDoorbellMode = in[40] >> 6
	if r.SendDoorbellMode != 0 && (receive || r.SendDoorbellMode != 2) {
		return fail(2)
	}
	// Public builder sets DBR-valid and ring-UMEM-valid; RQ type 3 means zero RQ.
	rqType := byte(3)
	alignment := uint64(63)
	if receive {
		rqType = 0
		alignment = 15
		r.LogSize = uint(in[33] >> 3 & 15)
	}
	if in[196] != rqType || receive && in[34]&0x80 == 0 || in[232] != 0x10 || in[268] != 0x80 {
		return fail(2)
	}
	if r.PD > 0xffffff || r.UAR > 0xffffff || r.SendCQ > 0xffffff || r.ReceiveCQ > 0xffffff || r.RingMemory == 0 || (r.DoorbellMemory == 0 && (r.SendDoorbellMode != 2 || r.DoorbellOffset != 0)) || r.RingOffset&alignment != 0 || r.DoorbellOffset&7 != 0 {
		return fail(3)
	}
	clean := append([]byte(nil), in...)
	clear(clean[:4])
	clean[25] = 0 // Local RC and UC SEND use the same owned queue/data path.
	clear(clean[28:32])
	clear(clean[36:40])
	clean[40] &^= 0xc0
	clear(clean[148:152])
	clear(clean[180:192])
	clear(clean[252:268])
	if receive {
		clean[33] &^= 0x78
		clean[34] &^= 0x80
	} else {
		clean[34] &^= 0x78
	}
	clean[196] = 0
	clean[232] = 0
	clean[268] = 0
	// Preserve user metadata in the adapter's full QPC, but it grants no access.
	clear(clean[41:44])
	clear(clean[192:196])
	for _, v := range clean {
		if v != 0 {
			return fail(2)
		}
	}
	return r, 0
}

// DuplexQPCreate is the public RC queue form with both send and receive work
// queues. Memory IDs alone do not distinguish host UMEM from device DUMEM;
// adapters must resolve their ownership and address domain before admission.
type DuplexQPCreate struct {
	SendQPCreate
	LogReceiveSize uint
}

func DecodeDuplexQPCreate(in []byte, outputSize int) (DuplexQPCreate, byte) {
	if len(in) != 272 {
		return DuplexQPCreate{}, 0x50
	}
	if outputSize < 16 {
		return DuplexQPCreate{}, 0x51
	}
	if in[196] != 0 || in[34]&0x80 != 0 || binary.BigEndian.Uint32(in[252:]) == 0 {
		return DuplexQPCreate{}, 2
	}
	normalized := append([]byte(nil), in...)
	logRQ := uint(in[33] >> 3 & 15)
	normalized[33] &^= 0x78
	normalized[196] = 3
	send, status := DecodeSendQPCreate(normalized, outputSize)
	if status != 0 {
		return DuplexQPCreate{}, status
	}
	return DuplexQPCreate{send, logRQ}, 0
}

// DuplexQPLayout describes the single-buffer RC layout: receive WQEs first,
// then send WQEBBs. This matches public rdma-core mlx5_calc_wq_size. Offsets
// remain relative to the supplied UMEM/DUMEM and confer no access rights.
type DuplexQPLayout struct {
	ReceiveOffset, ReceiveBytes uint64
	SendOffset, SendBytes       uint64
	TotalBytes                  uint64
}

func (r DuplexQPCreate) Layout() (DuplexQPLayout, error) {
	if r.LogSize > 15 || r.LogReceiveSize > 15 || r.RingOffset&63 != 0 {
		return DuplexQPLayout{}, ErrRange
	}
	rq := uint64(16) << r.LogReceiveSize
	sq := uint64(64) << r.LogSize
	if r.RingOffset > ^uint64(0)-(rq+sq) {
		return DuplexQPLayout{}, ErrRange
	}
	return DuplexQPLayout{r.RingOffset, rq, r.RingOffset + rq, sq, rq + sq}, nil
}
