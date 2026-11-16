// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import (
	"bytes"
	"encoding/binary"
)

// ControlChannel is the single outstanding request at a firmware-owned,
// zero-queue host endpoint. The adapter supplies the owned device RQ/CQ and
// executes its actual program. Busy retries never resend an accepted request.
// All methods run on the adapter's serialized event loop.
type ControlChannel struct {
	next           uint16
	request, reply []byte
	outbound       []byte
	pending        bool
	token          uint16
	port           uint8
	command        uint16
}

func (c *ControlChannel) Begin(register []byte) (packet []byte, err error) {
	return c.BeginPort(register, 0)
}

func (c *ControlChannel) BeginPort(register []byte, port uint8) (packet []byte, err error) {
	if c.pending {
		if c.command != 21 || port != c.port || !bytes.Equal(register, c.request) {
			return nil, ErrBusy
		}
		return nil, nil
	}
	packet, err = EncodePPCCPort(register, c.next, port)
	if err != nil {
		return nil, err
	}
	c.token, c.port = c.next, port
	c.next = (c.next + 1) & 0x3fff
	c.request = bytes.Clone(register)
	c.reply = nil
	c.pending = true
	c.command = 21
	c.outbound = bytes.Clone(packet)
	return packet, nil
}

// BeginPortUpdate shares the same single outstanding request and token space
// as PPCC. A changed port state must wait for the accepted request's actual
// reply; it must not overwrite or resend a consumed device RQ descriptor.
func (c *ControlChannel) BeginPortUpdate(port uint8, speedGbps uint32, enabled bool) ([]byte, error) {
	request, err := EncodePCCPortUpdate(0, port, speedGbps, enabled)
	if err != nil {
		return nil, err
	}
	if c.pending {
		if c.command != 17 || !bytes.Equal(request, c.request) {
			return nil, ErrBusy
		}
		return nil, nil
	}
	c.token, c.port, c.command = c.next, port, 17
	c.next = (c.next + 1) & 0x3fff
	c.request, c.reply, c.pending = request, nil, true
	packet := bytes.Clone(request)
	binary.LittleEndian.PutUint16(packet, c.token)
	c.outbound = bytes.Clone(packet)
	return packet, nil
}

// Outbound retains the exact token and payload until the receive queue accepts
// its completion. ReceiveQueue can retain partially delivered bytes across
// backpressure, so canceling and issuing a new token is not a valid retry.
func (c *ControlChannel) Outbound() []byte { return bytes.Clone(c.outbound) }
func (c *ControlChannel) MarkSent()        { c.outbound = nil }

// PortUpdatePending identifies the response consumer, including before the
// response arrives. Deliver still requires the current owned request token.
func (c *ControlChannel) PortUpdatePending() bool { return c.pending && c.command == 17 }

func (c *ControlChannel) TakePortUpdate() (byte, error) {
	if !c.Ready() || c.command != 17 {
		return 0, ErrBusy
	}
	status := byte(binary.LittleEndian.Uint32(c.reply) >> 24)
	c.CancelUnsent()
	return status, nil
}

// CancelUnsent is valid only when delivery did not consume an RQ descriptor.
func (c *ControlChannel) CancelUnsent() {
	c.pending = false
	c.request = nil
	c.reply = nil
	c.outbound = nil
}
func (c *ControlChannel) Deliver(reply []byte) error {
	if !c.pending || c.reply != nil || len(reply) < 8 || len(reply) > 260 || len(reply)%4 != 0 {
		return ErrPermission
	}
	h := binary.LittleEndian.Uint32(reply)
	if h&0x00ffffff != uint32(c.token)|0x8000 || binary.LittleEndian.Uint32(reply[4:]) != 0 {
		return ErrPermission
	}
	c.reply = bytes.Clone(reply)
	return nil
}
func (c *ControlChannel) Ready() bool { return c.pending && c.reply != nil }
func (c *ControlChannel) Take() ([]byte, byte, error) {
	if !c.Ready() || c.command != 21 {
		return nil, 0, ErrBusy
	}
	register, status, err := DecodePPCCPort(c.reply, c.token, c.port)
	c.CancelUnsent()
	return register, status, err
}
