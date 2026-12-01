// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: MIT
// Package introspection implements bounded, read-only requests over an already
// authenticated host/ECPF session. It never shares a DMA pointer across VMs.
package introspection

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"log/slog"
)

var ErrPending = errors.New("introspection read pending")
var ErrUnavailable = errors.New("introspection peer unavailable")
var ErrInvalid = errors.New("invalid introspection request")

const MaxRead = 1 << 20
const Chunk = 8192
const header = 40

var magic = []byte("VMIR0001")

type Channel struct {
	Manager          bool
	ReadMemory       func(uint64, []byte) error
	nonce, sequence  uint64
	tx, result       []byte
	address          uint64
	length, received uint32
	active, failed   bool
}

func (c *Channel) Bind(nonce uint64) {
	if c.nonce == nonce {
		return
	}
	c.nonce = nonce
	c.tx = nil
	c.result = nil
	c.active = false
	c.failed = false
	c.received = 0
}
func (c *Channel) Ready() bool { return c.nonce != 0 }

// CancelRead abandons the current operation without reusing its wire sequence.
// A late response is ignored, including after another read starts.
func (c *Channel) CancelRead() {
	c.tx, c.result = nil, nil
	c.active, c.failed, c.received = false, false, 0
}

func (c *Channel) CheckpointReady() error {
	if c.active && c.received != c.length && !c.failed || c.tx != nil {
		return ErrPending
	}
	return nil
}
func frame(kind byte, nonce, seq, address uint64, n uint32) []byte {
	b := make([]byte, header)
	copy(b, magic)
	b[8] = kind
	binary.BigEndian.PutUint64(b[12:], nonce)
	binary.BigEndian.PutUint64(b[20:], seq)
	binary.BigEndian.PutUint64(b[28:], address)
	binary.BigEndian.PutUint32(b[36:], n)
	return b
}
func (c *Channel) next() {
	n := min(uint32(Chunk), c.length-c.received)
	c.tx = frame(1, c.nonce, c.sequence, c.address+uint64(c.received), n)
}

// Read returns ErrPending without changing dst until all chunks have arrived.
func (c *Channel) Read(address uint64, dst []byte) error {
	if !c.Manager || !c.Ready() {
		return ErrUnavailable
	}
	if len(dst) == 0 || len(dst) > MaxRead || address > ^uint64(0)-uint64(len(dst)) {
		return ErrInvalid
	}
	// Completed, unconsumed data is expendable: no guest write has occurred.
	// This also releases a result whose original queue/key was destroyed.
	if c.active && (c.address != address || c.length != uint32(len(dst))) && (c.received == c.length || c.failed) {
		c.active = false
	}
	if !c.active {
		c.sequence++
		if c.sequence == 0 {
			c.sequence++
		}
		c.address = address
		c.length = uint32(len(dst))
		c.received = 0
		c.failed = false
		c.result = make([]byte, len(dst))
		c.active = true
		c.next()
		return ErrPending
	}
	if c.address != address || c.length != uint32(len(dst)) {
		return ErrPending
	}
	if c.failed {
		c.active = false
		c.result = nil
		return fmt.Errorf("%w: host DMA read failed", ErrUnavailable)
	}
	if c.received != c.length {
		return ErrPending
	}
	copy(dst, c.result)
	c.result = nil
	c.active = false
	return nil
}
func (c *Channel) Poll(send func([]byte) bool) {
	if c.tx != nil && send(c.tx) {
		c.tx = nil
	}
}

// Receive consumes this protocol's messages. Invalid or stale requests cannot
// reach ReadMemory. DMA errors are logged here and translated to a wire error.
func (c *Channel) Receive(b []byte) bool {
	if len(b) < 8 || !bytes.Equal(b[:8], magic) {
		return false
	}
	if len(b) < header || c.nonce == 0 || binary.BigEndian.Uint64(b[12:20]) != c.nonce || b[9] != 0 || b[10] != 0 || b[11] != 0 {
		return true
	}
	seq := binary.BigEndian.Uint64(b[20:28])
	a := binary.BigEndian.Uint64(b[28:36])
	n := binary.BigEndian.Uint32(b[36:40])
	if seq == 0 || n == 0 || n > Chunk || a > ^uint64(0)-uint64(n) {
		return true
	}
	if !c.Manager {
		if b[8] != 1 || len(b) != header || c.ReadMemory == nil || c.tx != nil {
			return true
		}
		data := make([]byte, n)
		response := frame(2, c.nonce, seq, a, n)
		if err := c.ReadMemory(a, data); err != nil {
			slog.Warn("introspection DMA read rejected", "address", a, "length", n, "error", err)
			response[8] = 3
		} else {
			response = append(response, data...)
		}
		c.tx = response
		return true
	}
	if !c.active || c.tx != nil || seq != c.sequence || a != c.address+uint64(c.received) || n != min(uint32(Chunk), c.length-c.received) {
		return true
	}
	if b[8] == 3 && len(b) == header {
		c.failed = true
		return true
	}
	if b[8] != 2 || len(b) != header+int(n) {
		return true
	}
	copy(c.result[c.received:], b[header:])
	c.received += n
	if c.received < c.length {
		c.next()
	}
	return true
}
