// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package queue

import (
	"encoding/binary"
	"errors"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dma"
)

var ErrSend = errors.New("invalid mlx5 SEND work request")

// SendQueue consumes RC SEND work requests for local device/host transport.
// Adapters serialize calls and bind the QP, PD, keys and destination to their
// owned resources. Network RC sequencing is handled by the network transport.
// Callbacks must be all-or-error: a failed Deliver has not accepted the message;
// a failed Complete has not published completion ownership. Retry never repeats
// a successful Deliver, even if publishing its completion failed.
type SendQueue struct {
	QPN, PD  uint32
	Ring     dma.Ring
	ReadKey  func(memory dma.Memory, key, pd uint32, address uint64, dst []byte) error
	Deliver  func(payload []byte) error
	Complete func(counter uint16, opcode byte) error
	consumer uint32
	pending  *pendingSend
}
type pendingSend struct {
	counter             uint32
	blocks              uint32
	signaled, delivered bool
	payload             []byte
}

func (q *SendQueue) Consumer() uint32 { return q.consumer }
func (q *SendQueue) Reset()           { q.consumer = 0; q.pending = nil }

// Submit accepts an exclusive WQEBB producer, including 16-bit wraparound.
// It retains only one bounded message while the destination is backpressured.
func (q *SendQueue) Submit(memory dma.Memory, qpn uint32, producer uint16) error {
	if qpn != q.QPN || qpn > 0xffffff || q.Ring.LogStride != 6 || q.Ring.LogSize > 15 || q.ReadKey == nil || q.Deliver == nil || q.Complete == nil {
		return ErrSend
	}
	pending := (uint32(producer) - q.consumer) & 0xffff
	if pending > 1<<q.Ring.LogSize {
		return ErrSend
	}
	for pending > 0 {
		if q.pending == nil {
			s, err := q.prepare(memory, pending)
			if err != nil {
				return err
			}
			q.pending = s
		}
		s := q.pending
		if s.blocks > pending {
			return ErrSend
		}
		if !s.delivered {
			if err := q.Deliver(s.payload); err != nil {
				return err
			}
			s.delivered = true
		}
		if s.signaled {
			if err := q.Complete(uint16(s.counter), 0xa); err != nil {
				return err
			}
		}
		q.consumer += s.blocks
		pending -= s.blocks
		q.pending = nil
	}
	return nil
}
func (q *SendQueue) prepare(memory dma.Memory, pending uint32) (*pendingSend, error) {
	var control [16]byte
	if err := q.Ring.Transfer(memory, uint64(q.consumer)*64, control[:], false); err != nil {
		return nil, err
	}
	ds := uint32(control[7] & 63)
	blocks := (ds + 3) / 4
	if ds < 2 || blocks > pending || control[3] != 0xa || binary.BigEndian.Uint16(control[1:]) != uint16(q.consumer) || binary.BigEndian.Uint32(control[4:])>>8 != q.QPN {
		return nil, ErrSend
	}
	// Completion mode 1 (CQE on first error), used by public PCC startup,
	// consumes successful sends without generating a success CQE. Mode 2
	// requests a success CQE. Forced EQE mode 3 is not implemented here.
	// No immediate data, inline data, fence or signature modes in this path.
	if control[0] != 0 || control[7]&0xc0 != 0 || control[8] != 0 || control[9] != 0 || control[10] != 0 || (control[11] != 0 && control[11] != 4 && control[11] != 8) || binary.BigEndian.Uint32(control[12:]) != 0 {
		return nil, ErrSend
	}
	descriptor := make([]byte, ds*16)
	if err := q.Ring.Transfer(memory, uint64(q.consumer)*64, descriptor, false); err != nil {
		return nil, err
	}
	total := uint32(0)
	for offset := 16; offset < len(descriptor); offset += 16 {
		n := binary.BigEndian.Uint32(descriptor[offset:])
		if n > 1<<20-total {
			return nil, ErrSend
		}
		total += n
	}
	s := &pendingSend{counter: q.consumer, blocks: blocks, signaled: control[11]&8 != 0, payload: make([]byte, total)}
	start := 0
	for offset := 16; offset < len(descriptor); offset += 16 {
		n := int(binary.BigEndian.Uint32(descriptor[offset:]))
		key := binary.BigEndian.Uint32(descriptor[offset+4:])
		address := binary.BigEndian.Uint64(descriptor[offset+8:])
		if address > ^uint64(0)-uint64(n) {
			return nil, ErrSend
		}
		if err := q.ReadKey(memory, key, q.PD, address, s.payload[start:start+n]); err != nil {
			return nil, err
		}
		start += n
	}
	return s, nil
}
