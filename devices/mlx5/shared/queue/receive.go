// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package queue

import (
	"bytes"
	"encoding/binary"
	"errors"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dma"
)

var ErrReceive = errors.New("invalid or unavailable mlx5 receive work request")

// ReceiveQueue delivers local RC SEND payloads into posted receive data segments.
// Adapters serialize calls, supply the live producer, authenticate keys/PD and
// publish completion ownership only after all data writes have succeeded.
// WriteKey must be all-or-error for one segment. A completion retry never repeats
// successful writes. Until success the caller must retry the same payload.
type ReceiveQueue struct {
	PD       uint32
	Ring     dma.Ring
	CheckKey func(key, pd uint32, address, length uint64) error
	WriteKey func(key, pd uint32, address uint64, src []byte) error
	Complete func(counter uint16, length uint32) error
	consumer uint32
	pending  *pendingReceive
}
type receiveSegment struct {
	key        uint32
	address    uint64
	start, end int
}
type pendingReceive struct {
	payload  []byte
	segments []receiveSegment
	next     int
}

func (q *ReceiveQueue) Consumer() uint32 { return q.consumer }
func (q *ReceiveQueue) Reset()           { q.consumer = 0; q.pending = nil }
func (q *ReceiveQueue) Deliver(memory dma.Memory, producer uint16, payload []byte) error {
	if len(payload) > 1<<20 || q.Ring.LogStride < 4 || q.Ring.LogStride > 8 || q.Ring.LogSize > 15 || q.CheckKey == nil || q.WriteKey == nil || q.Complete == nil {
		return ErrReceive
	}
	available := (uint32(producer) - q.consumer) & 65535
	if available == 0 || available > 1<<q.Ring.LogSize {
		return ErrReceive
	}
	if q.pending == nil {
		descriptor := make([]byte, 1<<q.Ring.LogStride)
		if err := q.Ring.Transfer(memory, uint64(q.consumer)<<q.Ring.LogStride, descriptor, false); err != nil {
			return err
		}
		pending := &pendingReceive{payload: append([]byte(nil), payload...)}
		offset := 0
		for i := 0; i < len(descriptor) && offset < len(payload); i += 16 {
			length := uint64(binary.BigEndian.Uint32(descriptor[i:]))
			key := binary.BigEndian.Uint32(descriptor[i+4:])
			address := binary.BigEndian.Uint64(descriptor[i+8:])
			if length == 0 {
				continue
			}
			length = min(length, uint64(len(payload)-offset))
			if address > ^uint64(0)-length {
				return ErrReceive
			}
			if err := q.CheckKey(key, q.PD, address, length); err != nil {
				return err
			}
			pending.segments = append(pending.segments, receiveSegment{key, address, offset, offset + int(length)})
			offset += int(length)
		}
		if offset != len(payload) {
			return ErrReceive
		}
		q.pending = pending
	} else if !bytes.Equal(q.pending.payload, payload) {
		return ErrReceive
	}
	pending := q.pending
	for pending.next < len(pending.segments) {
		segment := pending.segments[pending.next]
		if err := q.CheckKey(segment.key, q.PD, segment.address, uint64(segment.end-segment.start)); err != nil {
			return err
		}
		if err := q.WriteKey(segment.key, q.PD, segment.address, pending.payload[segment.start:segment.end]); err != nil {
			return err
		}
		pending.next++
	}
	if err := q.Complete(uint16(q.consumer), uint32(len(payload))); err != nil {
		return err
	}
	q.consumer++
	q.pending = nil
	return nil
}
