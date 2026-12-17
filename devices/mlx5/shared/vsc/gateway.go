// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package vsc

import (
	"encoding/binary"
	"time"
)

// RegisterPending leaves ICMD busy until a real asynchronous register reply arrives.
const RegisterPending byte = 255

const mailboxSize = 1024
const icmdIdleTimeout = 10 * time.Second

// Gateway implements the functional VSC selector/semaphore and chip discovery
// registers and a bounded register-access ICMD mailbox. Direct flash memory access, persistent
// NVConfig and CR-space writes are absent. A separate advisory flash-programming
// semaphore does not grant update authority; the register callback owns that policy.
// Those unsupported spaces are never advertised as supported.
type Gateway struct {
	checkpointFrozenAt                            time.Time
	chip, space, ticket, semaphore, address, data uint32
	icmdSemaphore, command                        uint32
	flashSemaphore                                uint32
	flashActivity                                 time.Time
	mailbox                                       [mailboxSize]byte
	icmdActivity                                  time.Time
	// AccessRegister executes the function's existing register authority in the
	// serialized frontend context. A nil handler leaves ICMD unadvertised.
	// Payloads are big-endian. Status is the MFT register TLV status, not ICMD status.
	AccessRegister func(id uint16, write bool, payload []byte) byte
	// Preboot callbacks expose NODNIC only on an eligible physical host function.
	PrebootRead  func(uint32) uint32
	PrebootWrite func(uint32, uint32)
}

func New(chip uint32) *Gateway { return &Gateway{chip: chip} }
func (g *Gateway) Reset() {
	*g = Gateway{chip: g.chip, AccessRegister: g.AccessRegister, PrebootRead: g.PrebootRead, PrebootWrite: g.PrebootWrite}
}
func (g *Gateway) Read(offset uint64, size uint32) uint64 {
	if (size != 1 && size != 2 && size != 4) || offset%uint64(size) != 0 || offset+uint64(size) > 24 {
		return 0
	}
	var value uint32
	switch offset &^ 3 {
	case 4:
		value = g.space
		if g.space == 4 && g.PrebootRead != nil && g.PrebootWrite != nil || g.space == 2 || g.AccessRegister != nil && (g.space == 1 || g.space == 3 || g.space == 10) {
			value |= 1 << 29
		}
	case 8:
		g.ticket++
		if g.ticket == 0 {
			g.ticket++
		}
		value = g.ticket
	case 12:
		value = g.semaphore
	case 16:
		value = g.address
	case 20:
		value = g.data
	}
	return uint64(value>>(8*(offset%4))) & ((uint64(1) << (size * 8)) - 1)
}
func (g *Gateway) Write(offset, value uint64, size uint32) {
	if offset == 4 && size == 2 {
		g.space = uint32(value) & 0xffff
		return
	}
	if size != 4 || offset%4 != 0 {
		return
	}
	v := uint32(value)
	switch offset {
	case 4:
		g.space = v & 0xffff
	case 12:
		if v == 0 || g.semaphore == 0 {
			g.semaphore = v
		}
	case 20:
		g.data = v
	case 16:
		g.address = v ^ (1 << 31)
		if g.semaphore == 0 || v&3 != 0 {
			g.address |= 1 << 30
			return
		}
		address := v & 0x3fffffff
		var ok bool
		if v&(1<<31) != 0 {
			ok = g.writeSpace(address, g.data)
		} else {
			g.data, ok = g.readSpace(address)
		}
		if !ok {
			g.address |= 1 << 30
		}
	}
}

func (g *Gateway) expireICMD() {
	if g.flashSemaphore != 0 && time.Since(g.flashActivity) >= icmdIdleTimeout {
		g.flashSemaphore = 0
	}

	if g.icmdSemaphore != 0 && time.Since(g.icmdActivity) >= icmdIdleTimeout {
		g.icmdSemaphore, g.command = 0, 0
		clear(g.mailbox[:])
	}
}

func (g *Gateway) touchICMD(address uint32) {
	if g.icmdSemaphore != 0 && (address == 0 || address >= 0x100000 && address <= 0x100000+mailboxSize-4) {
		g.icmdActivity = time.Now()
	}
}

func (g *Gateway) readSpace(address uint32) (uint32, bool) {
	if g.space == 4 && g.PrebootRead != nil && g.PrebootWrite != nil {
		return g.PrebootRead(address), true
	}
	g.expireICMD()
	if g.space == 2 {
		switch address {
		case 0xf0014:
			return g.chip, true
		case 0xb5f04:
			return 0, true
		}
		return 0, false
	}
	if g.AccessRegister == nil {
		return 0, false
	}
	switch g.space {
	case 10:
		if address == 0 {
			return g.icmdSemaphore, true
		}
		if address == 0x10 {
			return g.flashSemaphore, true
		}
	case 1, 3:
		g.touchICMD(address)
		switch address {
		case 0:
			if g.command&1 != 0 {
				g.submit()
			}
			return g.command, true
		case 0x1000:
			return mailboxSize, true
		case 0x1008:
			return 0, true
		}
		if address >= 0x100000 && address <= 0x100000+mailboxSize-4 {
			return binary.BigEndian.Uint32(g.mailbox[address-0x100000:]), true
		}
	}
	return 0, false
}

func (g *Gateway) writeSpace(address, value uint32) bool {
	if g.space == 4 && g.PrebootRead != nil && g.PrebootWrite != nil {
		g.PrebootWrite(address, value)
		return true
	}
	g.expireICMD()
	if g.AccessRegister == nil {
		return false
	}
	switch g.space {
	case 10:
		if address == 0x10 {
			if value == 0 || g.flashSemaphore == 0 {
				g.flashSemaphore = value
				g.flashActivity = time.Now()
			}
			return true
		}
		if address != 0 {
			return false
		}
		if value == 0 || g.icmdSemaphore == 0 {
			g.icmdSemaphore = value
			g.icmdActivity = time.Now()
			if value == 0 {
				g.command = 0
				clear(g.mailbox[:])
			}
		}
		return true
	case 1, 3:
		if g.icmdSemaphore == 0 {
			return false
		}
		g.touchICMD(address)
		if g.command&1 != 0 {
			return false
		}
		if address == 0 {
			g.command = value & 0xffff0001
			if value&1 != 0 {
				g.submit()
			}
			return true
		}
		if address >= 0x100000 && address <= 0x100000+mailboxSize-4 {
			binary.BigEndian.PutUint32(g.mailbox[address-0x100000:], value)
			return true
		}
	}
	return false
}

func (g *Gateway) submit() {
	status := uint32(0)
	if g.command>>16 != 0x9001 {
		status = 7 // Unsupported ICMD opcode: no flashing or general firmware execution.
	} else if id, method, payload, valid := RegisterRequest(g.mailbox[:]); !valid {
		status = 3
	} else {
		// A deferred callback must retain the original request for subsequent
		// busy-bit polls. Do not expose partial callback output to the guest.
		result := append([]byte(nil), payload...)
		registerStatus := g.AccessRegister(id, method == 2, result)
		if registerStatus == RegisterPending {
			return
		}
		copy(payload, result)
		g.mailbox[2] = registerStatus
		if g.flashSemaphore != 0 && method == 2 && (id == 0x9062 || id == 0x9063) && g.mailbox[2] == 0 {
			g.flashActivity = time.Now()
		}
		g.mailbox[6] |= 0x80
	}
	g.command = g.command&0xffff0000 | status<<8
}

// RegisterRequest is the bounded operation/register TLV decoder used by the
// existing BF3 management gateway. It retains the native register wire payload.
func RegisterRequest(b []byte) (uint16, byte, []byte, bool) {
	if len(b) < 20 || binary.BigEndian.Uint16(b[:2]) != 0x0804 || b[2] != 0 || b[3] != 0 || b[6] != 1 && b[6] != 2 || b[7] != 1 {
		return 0, 0, nil, false
	}
	tlv := binary.BigEndian.Uint16(b[16:18])
	n := int(tlv&0x7ff)*4 - 4
	if tlv>>11 != 3 || n <= 0 || n > 512 || 20+n > len(b) || binary.BigEndian.Uint16(b[18:20]) != 0 {
		return 0, 0, nil, false
	}
	return binary.BigEndian.Uint16(b[4:6]), b[6], b[20 : 20+n], true
}
