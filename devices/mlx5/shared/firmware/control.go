// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package firmware

import (
	"encoding/binary"
	"fmt"
	"time"
)

const MaxImageBytes = 64 << 20
const transferIdleTimeout = 10 * time.Second

type Operation byte

const (
	Stage    Operation = 1
	Activate Operation = 2
)

// Request owns Data until its matching reply. Durable work runs outside the
// serialized register context. Stage must verify its allowlisted digest; an
// Activate reply must follow durable selection, never just queued work.
type Request struct {
	Epoch     uint64
	Operation Operation
	Data      []byte
	Digest    [32]byte
}
type Reply struct {
	Epoch     uint64
	Operation Operation
	Digest    [32]byte
	ErrorCode byte
}

// Controller owns one function's bounded MCC/MCDA session. The adapter decides
// which authenticated function may construct one; this type grants no role.
type Controller struct {
	Requests           chan Request
	Replies            chan Reply
	allowedSizes       map[uint32]bool
	MaxSize            uint32
	epoch              uint64
	handle, nextHandle uint32
	state, errorCode   byte
	data               []byte
	next               uint32
	verified           [32]byte
	pending            Operation
	lastActivity       time.Time
	now                func() time.Time
}

func NewController(sizes []uint32) (*Controller, error) {
	c := &Controller{Requests: make(chan Request, 1), Replies: make(chan Reply, 2), allowedSizes: make(map[uint32]bool), epoch: 1, now: time.Now}
	for _, size := range sizes {
		if size == 0 || size > MaxImageBytes || size%4 != 0 {
			return nil, fmt.Errorf("invalid firmware component size %d", size)
		}
		c.allowedSizes[size] = true
		c.MaxSize = max(c.MaxSize, size)
	}
	if len(c.allowedSizes) == 0 || len(c.allowedSizes) > 16 {
		return nil, fmt.Errorf("firmware catalog requires 1..16 component sizes")
	}
	c.newHandle()
	return c, nil
}
func (c *Controller) newHandle() {
	c.nextHandle = (c.nextHandle + 1) & 0xffffff
	if c.nextHandle == 0 {
		c.nextHandle = 1
	}
	c.handle = c.nextHandle
}
func (c *Controller) Reset() {
	c.epoch++
	c.state, c.errorCode, c.next, c.pending = 0, 0, 0, 0
	c.data = nil // An old in-flight worker may still own its immutable buffer.
	c.verified = [32]byte{}
	for {
		select {
		case <-c.Requests:
		default:
			goto replies
		}
	}
replies:
	for {
		select {
		case <-c.Replies:
		default:
			c.newHandle()
			return
		}
	}
}
func (c *Controller) poll() {
	for {
		select {
		case reply := <-c.Replies:
			if reply.Epoch != c.epoch || reply.Operation != c.pending {
				continue
			}
			c.pending = 0
			c.lastActivity = c.now()
			c.data = nil
			c.state = 1
			c.errorCode = reply.ErrorCode
			if reply.ErrorCode != 0 {
				c.verified = [32]byte{}
			} else if reply.Operation == Stage {
				c.verified = reply.Digest
			}
		default:
			return
		}
	}
}
func (c *Controller) expire() {
	if c.state != 0 && c.pending == 0 && c.now().Sub(c.lastActivity) >= transferIdleTimeout {
		c.Reset()
	}
}
func (c *Controller) submit(kind Operation) byte {
	request := Request{Epoch: c.epoch, Operation: kind, Digest: c.verified}
	if kind == Stage {
		request.Data = c.data
	}
	select {
	case c.Requests <- request:
		c.pending = kind
		c.errorCode = 0
		if kind == Stage {
			c.state = 4
		} else {
			c.state = 6
		}
		return 0
	default:
		return 8 // Register resource unavailable; nothing accepted.
	}
}

// Register handles local BOOT_IMG MCC and MCDA only. Status values are the
// standard register TLV statuses; 8 permits MFT's bounded resource retry.
func (c *Controller) Register(id uint16, write bool, data []byte) (byte, bool) {
	if id != 0x9062 && id != 0x9063 {
		return 0, false
	}
	c.poll()
	c.expire()
	if id == 0x9063 {
		return c.writeData(write, data), true
	}
	return c.control(write, data), true
}
func allZero(data []byte) bool {
	for _, v := range data {
		if v != 0 {
			return false
		}
	}
	return true
}
func (c *Controller) control(write bool, p []byte) byte {
	if len(p) != 32 || !allZero(p[:3]) || !allZero(p[4:6]) || binary.BigEndian.Uint16(p[6:8]) != 0 || p[8] != 0 || !allZero(p[12:16]) || !allZero(p[20:]) {
		return 7
	}
	instruction := p[3]
	handle := binary.BigEndian.Uint32(p[8:12])
	size := binary.BigEndian.Uint32(p[16:20])
	if !write && (instruction != 0 || size != 0) {
		return 7
	}
	if write {
		if instruction == 0 {
			return 7
		}
		if instruction != 1 && instruction != 10 && handle != c.handle {
			return 7
		}
		if instruction != 3 && size != 0 {
			return 7
		}
		switch instruction {
		case 1: // LOCK_UPDATE_HANDLE
			if handle != c.handle || c.state != 0 {
				return 8
			}
			c.state = 1
			c.errorCode = 0
		case 2: // RELEASE_UPDATE_HANDLE
			if c.pending != 0 {
				return 8
			}
			if c.errorCode != 0 {
				clear(p)
				p[14], p[15] = c.errorCode, c.state
				return 7 // A failed durable activation must fail the burn.
			}
			if c.state != 1 {
				return 7
			}
			c.Reset()
		case 3: // UPDATE_COMPONENT, BOOT_IMG at component index zero.
			if c.state != 1 || c.pending != 0 || !c.allowedSizes[size] {
				return 7
			}
			c.data = make([]byte, int(size))
			c.next = 0
			c.verified = [32]byte{}
			c.errorCode = 0
			c.state = 3
		case 4: // MFT requires verification to finish before SET is acknowledged.
			// Resource-unavailable makes its bounded retry wait for the worker;
			// reporting VERIFY here would prematurely fail its LOCKED check.
			if c.pending == Stage {
				return 8
			}
			if c.state == 1 && c.errorCode != 0 {
				clear(p)
				p[14], p[15] = c.errorCode, c.state
				return 7
			}
			if c.state == 1 && c.verified != [32]byte{} {
				break
			}
			if c.state != 3 || c.next != uint32(len(c.data)) {
				return 7
			}
			if status := c.submit(Stage); status != 0 {
				return status
			}
			return 8 // No success before durable Stage has completed.
		case 5, 6: // ACTIVATE_COMPONENT / ACTIVATE_ALL.
			if c.pending == Activate {
				break
			}
			if c.state != 1 || c.verified == [32]byte{} || c.errorCode != 0 {
				return 7
			}
			if status := c.submit(Activate); status != 0 {
				return status
			}
		case 8: // CANCEL: an activation already committing cannot be rolled back.
			if c.pending == Activate {
				return 8
			}
			saved := c.handle
			c.Reset()
			c.handle = saved
			c.state = 1
		case 9: // CHECK_UPDATE_HANDLE
			if c.state == 0 {
				return 7
			}
		case 10: // FORCE_HANDLE_RELEASE only after idle expiry (or already idle).
			if c.state != 0 {
				return 8
			}
		default:
			return 6
		}
	}
	if write {
		c.lastActivity = c.now()
	}
	clear(p)
	p[3] = instruction
	binary.BigEndian.PutUint32(p[8:12], c.handle)
	p[14], p[15] = c.errorCode, c.state
	progress := byte(0)
	if c.pending != 0 {
		progress = 101
	} else if len(c.data) != 0 {
		progress = byte(uint64(c.next) * 100 / uint64(len(c.data)))
	}
	binary.BigEndian.PutUint32(p[12:16], uint32(progress)<<16|uint32(c.errorCode)<<8|uint32(c.state))
	binary.BigEndian.PutUint32(p[16:20], uint32(len(c.data)))
	return 0
}
func (c *Controller) writeData(write bool, p []byte) byte {
	if !write {
		return 6
	}
	if len(p) != 144 || p[0] != 0 || !allZero(p[8:10]) || !allZero(p[12:16]) {
		return 7
	}
	handle := binary.BigEndian.Uint32(p[:4])
	offset := binary.BigEndian.Uint32(p[4:8])
	size := uint32(binary.BigEndian.Uint16(p[10:12]))
	if handle != c.handle || c.state != 3 || c.pending != 0 || size == 0 || size > 128 || size%4 != 0 || offset != c.next || uint64(offset)+uint64(size) > uint64(len(c.data)) || !allZero(p[16+size:]) {
		return 7
	}
	// MFT's direct MCDA transport encodes each file dword little-endian before
	// packing the register's big-endian words. Recover the original file bytes.
	for i := uint32(0); i < size; i += 4 {
		binary.LittleEndian.PutUint32(c.data[offset+i:offset+i+4], binary.BigEndian.Uint32(p[16+i:20+i]))
	}
	c.next += size
	c.lastActivity = c.now()
	return 0
}
