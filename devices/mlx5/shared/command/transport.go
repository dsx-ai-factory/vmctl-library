// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

// Package command implements mlx5 command transport; the device owns dispatch.
package command

import (
	"encoding/binary"
	"errors"
	"fmt"
	"slices"

	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dma"
)

const (
	Stride  = 64
	Slots   = 32
	MaxSize = 64 << 10
)

// ErrPending is internal: dispatch has retained a bounded asynchronous operation.
// The owner must keep the command descriptor hardware-owned until completion.
var ErrPending = errors.New("mlx5 command awaits peer acknowledgment")

type Block struct {
	Address uint64
	Data    [576]byte
}

// Transport borrows DMA and owns separate reusable input/output snapshots.
// All calls run synchronously on the device's event thread.
type Transport struct {
	Memory        dma.Memory
	Queue         uint64
	Input, Output []Block
}

type DMAError struct {
	Operation string
	Cause     error
}

func (e *DMAError) Error() string               { return fmt.Sprintf("%s: %v", e.Operation, e.Cause) }
func (e *DMAError) Unwrap() error               { return e.Cause }
func failure(operation string, err error) error { return &DMAError{operation, err} }
func (m *Transport) Complete(Address uint64, descriptor *[Stride]byte, status byte) error {
	descriptor[63] = status << 1
	descriptor[61] = 0
	descriptor[61] = ^XOR(descriptor[:])
	// Payload and signature precede ownership. Never release a Command whose
	// output could not be written. Do not overwrite the driver's input fields.
	if err := m.Memory.Write(Address+32, descriptor[32:63]); err != nil {
		return failure("write command completion", err)
	}
	if err := m.Memory.Write(Address+63, descriptor[63:]); err != nil {
		return failure("release command ownership", err)
	}
	return nil
}

func (m *Transport) Command(d *[Stride]byte, dispatch func([]byte, []byte) error) (byte, error) {
	if d[0] != 7 {
		return 0x10, nil // invalid Command transport
	}
	if XOR(d[:]) != 0xff {
		return 1, nil
	}
	inLength, outLength := binary.BigEndian.Uint32(d[4:8]), binary.BigEndian.Uint32(d[56:60])
	if inLength < 16 || inLength > MaxSize {
		return 7, nil
	}
	if outLength < 8 || outLength > MaxSize {
		return 8, nil
	}
	inBlocks, status, err := m.ReadChain(&m.Input, binary.BigEndian.Uint64(d[8:16]), inLength-16, d[60], 5)
	if err != nil || status != 0 {
		return status, err
	}
	outBlocks, status, err := m.ReadChain(&m.Output, binary.BigEndian.Uint64(d[48:56]), max(outLength, 16)-16, d[60], 4)
	if err != nil || status != 0 {
		return status, err
	}
	input, output := make([]byte, int(inLength)), make([]byte, int(outLength))
	copy(input, d[16:32])
	for i, block := range inBlocks {
		copy(input[16+i*512:], block.Data[:512])
	}

	finish := func() error {
		copy(d[32:48], output)
		for i := range outBlocks {
			block := &outBlocks[i]
			clear(block.Data[:512])
			copy(block.Data[:512], output[16+i*512:])
			block.Data[574] = ^XOR(block.Data[512:574])
			block.Data[575] = ^XOR(block.Data[:575])
			if err := m.Memory.Write(block.Address, block.Data[:]); err != nil {
				return failure("write output mailbox", err)
			}
		}
		return nil
	}
	if err := dispatch(input, output); err != nil {
		var pending *Pending
		if errors.As(err, &pending) {
			// The next command may reuse the transport's mailbox scratch storage.
			outBlocks = slices.Clone(outBlocks)
			pending.output, pending.finish = output, finish
		}
		return 6, err
	}
	if err := finish(); err != nil {
		return 6, err
	}

	return 0, nil
}

func (m *Transport) ReadChain(storage *[]Block, Address uint64, length uint32, token, alignmentStatus byte) ([]Block, byte, error) {
	count := (int(length) + 511) / 512
	*storage = slices.Grow((*storage)[:0], count)[:count]
	blocks := *storage
	for i := range count {
		if Address == 0 || Address%1024 != 0 || Address > ^uint64(0)-575 {
			return nil, alignmentStatus, nil
		}
		if Address >= m.Queue && Address-m.Queue < Slots*Stride {
			return nil, 0x10, nil
		}
		// At most 128 blocks: avoid a per-Command visited-Address map.
		for j := 0; j < i; j++ {
			if blocks[j].Address == Address {
				return nil, 0x10, nil
			}
		}
		block := &blocks[i]
		block.Address = Address
		if err := m.Memory.Read(Address, block.Data[:]); err != nil {
			return nil, 6, failure("read command mailbox", err)
		}
		if binary.BigEndian.Uint32(block.Data[568:572]) != uint32(i) {
			return nil, 3, nil
		}
		if block.Data[573] != token {
			return nil, 2, nil
		}
		Address = binary.BigEndian.Uint64(block.Data[560:568])
	}
	// Linux caches oversized input chains. Ignore unused tail blocks, as length
	// is authoritative; do not traverse, read or write the tail.
	return blocks, 0, nil
}

func XOR(Data []byte) byte {
	var result byte
	for _, b := range Data {
		result ^= b
	}
	return result
}
