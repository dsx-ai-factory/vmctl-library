// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import (
	"context"
	"encoding/binary"
	"fmt"
	"math/bits"
)

// Thread is architectural integer state. Device adapters own and serialize it.
// Retired counts completed instructions; a fault leaves PC at the faulting one.
// No DPA operating-system or PCC runtime services are implied by this state.
type Thread struct {
	outbox      outboxSelection
	allocation  *threadAllocation
	windows     [2]windowSelection
	X           [32]uint64
	PC, Retired uint64
	// SelectedUAR is meaningful only after HasSelectedUAR and a live binding
	// check by the device adapter at each outbox access.
	SelectedUAR      uint16
	HasSelectedUAR   bool
	selectedProcess  Handle
	selectedMemory   *Space
	selectedBinding  uint64
	executionMemory  *Space
	executionProcess Handle
	startX           [32]uint64
	startPC          uint64
	stopped          bool
	stopReason       ThreadStopReason
	started          bool
	pendingWake      bool
	fault            error
}

type Trap struct {
	PC          uint64
	Instruction uint32
	Cause       string
	Err         error
}

func (t *Trap) Error() string {
	return fmt.Sprintf("DPA trap at %#x instruction %#x: %s (%v)", t.PC, t.Instruction, t.Cause, t.Err)
}
func (t *Trap) Unwrap() error { return t.Err }

// Run executes at most budget integer instructions in an owned process. The
// lifecycle lock fences reset, unmapping and concurrent transfers for this slice.
// Callers must use finite slices; cancellation is checked every instruction.
// nil means the slice expired, not that a program completed or PCC is ready.
func (p *Processes) Run(ctx context.Context, owner uint16, id Handle, thread *Thread, budget uint64) error {
	if thread == nil || budget == 0 || budget > 100000 {
		return ErrLimit
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.checkpointUnbound {
		return ErrPermission
	}
	memory, err := p.lookup(owner, id)
	if err != nil {
		return err
	}
	if thread.allocation != nil && thread.allocation.closed {
		return ErrClosed
	}
	if entry := p.entries[id]; entry.exited {
		return &ProcessExit{Status: entry.status}
	}
	if thread.executionMemory == nil {
		thread.executionMemory, thread.executionProcess = memory, id
		thread.startX, thread.startPC = thread.X, thread.PC
		thread.windows[0] = p.entries[id].defaultWindow
		thread.outbox = p.entries[id].defaultOutbox
	} else if thread.executionMemory != memory || thread.executionProcess != id {
		return ErrPermission
	}
	if thread.fault != nil {
		return thread.fault
	}
	if thread.stopped {
		return &ThreadStop{Reason: thread.stopReason}
	}
	p.initializePrimaryOutbox(id, thread)
	thread.started = true
	for i := uint64(0); i < budget; i++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := thread.step(processMemory{memory, p, id, thread}); err != nil {
			if trap, ok := err.(*Trap); ok && trap.Cause == "environment call" && thread.X[17] == 0 && thread.X[10] <= 2 {
				thread.stopped, thread.stopReason = true, ThreadStopReason(thread.X[10])
				if thread.pendingWake && thread.stopReason == ThreadWaiting {
					thread.stopReason = ThreadRetrigger
				}
				thread.pendingWake = false
				// Public PCC handlers select the UAR on first entry only.
				// Preserve it across reschedule; every MMIO access revalidates
				// its generation. A finished thread cannot use it again.
				if thread.stopReason == ThreadFinished {
					thread.HasSelectedUAR = false
					thread.selectedMemory = nil
					thread.selectedBinding = 0
				}
				thread.PC += 4
				thread.Retired++
				return &ThreadStop{Reason: thread.stopReason}
			}
			if trap, ok := err.(*Trap); ok && trap.Cause == "environment call" && thread.X[17] == 4 && thread.X[10] <= 255 {
				entry := p.entries[id]
				entry.exited, entry.status = true, byte(thread.X[10])
				entry.extensions = nil
				entry.windows = nil
				memory.Close()
				p.forgetMemoryObjects(id)
				p.entries[id] = entry
				thread.PC += 4
				thread.Retired++
				return &ProcessExit{Status: entry.status}
			}
			if trap, ok := err.(*Trap); ok && trap.Cause == "environment call" && (thread.X[17] == 3 || thread.X[17] == 7) {
				slot := 0
				if thread.X[17] == 7 {
					slot = 1
				}
				requested := thread.X[10]
				binding, ok := p.entries[id].windows[uint16(requested)]
				thread.windows[slot] = windowSelection{}
				thread.X[10] = 0
				if requested <= 0xffff && ok {
					thread.windows[slot] = windowSelection{id: uint16(requested), generation: binding.generation, selected: true}
					thread.X[10] = 1
				}
				thread.PC += 4
				thread.Retired++
				continue
			}
			if trap, ok := err.(*Trap); ok && trap.Cause == "environment call" && thread.X[17] == 2 {
				requested := thread.X[10]
				binding, exists := p.entries[id].outboxes[uint16(requested)]
				thread.X[10] = 0
				if requested <= 0xffff && exists {
					thread.outbox = outboxSelection{uint16(requested), binding.generation, true}
					thread.X[10] = 1
				}
				thread.PC += 4
				thread.Retired++
				continue
			}
			if trap, ok := err.(*Trap); ok && trap.Cause == "environment call" && thread.X[17] == 5 {
				// Public FlexIO config_uar_extension: a0=id, a1=token,
				// nonzero return means selection succeeded.
				requested := thread.X[10]
				binding, exists := p.entries[id].extensions[uint16(requested)]
				thread.X[10] = 0
				if requested <= 0xffff && exists && binding.token == thread.X[11] {
					thread.SelectedUAR = uint16(requested)
					thread.HasSelectedUAR = true
					thread.selectedProcess = id
					thread.selectedMemory = memory
					thread.selectedBinding = binding.generation
					thread.X[10] = 1
				}
				thread.PC += 4
				thread.Retired++
				continue
			}
			if trap, ok := err.(*Trap); ok && trap.Cause == "environment call" && thread.X[17] == 11 {
				result := ringPCCPriority(p.entries[id], thread.X[10], thread.X[11], thread.X[12])
				thread.X[10] = 1
				if result == nil {
					thread.X[10] = 0
				}
				thread.PC += 4
				thread.Retired++
				continue
			}
			// Owned device threads retain a terminal execution fault. Bare
			// architectural states remain reusable by instruction harnesses.
			if thread.allocation != nil {
				thread.fault = err
				entry := p.entries[id]
				entry.status = 1 // Emulator execution fault; retain resources for inspection.
				p.entries[id] = entry
			}
			return err
		}
	}
	return nil
}

func signed(v uint32, bits uint) uint64 { return uint64(int64(int32(v<<(32-bits))) >> (32 - bits)) }
func word(v uint64) uint64              { return uint64(int64(int32(v))) }
func (t *Thread) step(memory executionMemory) error {
	pc := t.PC
	ins := uint32(0)
	trap := func(cause string, err error) error { return &Trap{PC: pc, Instruction: ins, Cause: cause, Err: err} }
	if pc&1 != 0 {
		return trap("instruction alignment", nil)
	}
	var buf [8]byte
	if err := memory.Fetch(pc, buf[:2]); err != nil {
		return trap("instruction access", err)
	}
	short := binary.LittleEndian.Uint16(buf[:2])
	length := uint64(2)
	if short&3 != 3 {
		ins = uint32(short)
		expanded, ok := expandCompressed(short)
		if !ok {
			return trap("unsupported compressed instruction", nil)
		}
		ins = expanded
	} else {
		length = 4
		if err := memory.Fetch(pc, buf[:4]); err != nil {
			return trap("instruction access", err)
		}
		ins = binary.LittleEndian.Uint32(buf[:4])
	}
	t.X[0] = 0
	op, rd, f3, rs1, rs2, f7 := ins&127, (ins>>7)&31, (ins>>12)&7, (ins>>15)&31, (ins>>20)&31, ins>>25
	a, b := t.X[rs1], t.X[rs2]
	imm := signed(ins>>20, 12)
	next := pc + length
	value := uint64(0)
	write := false
	illegal := func() error { return trap("unsupported instruction", nil) }
	switch op {
	case 0x2f:
		if (ins>>27 != 0 && ins>>27 != 1 && ins>>27 != 8 && ins>>27 != 12) || (f3 != 2 && f3 != 3) {
			return illegal()
		}
		var err error
		value, err = memory.atomic(a, 1<<f3, b, ins>>27)
		if err != nil {
			return trap("atomic access", err)
		}
		write = true
	case 0x37:
		value = signed(ins&0xfffff000, 32)
		write = true
	case 0x17:
		value = pc + signed(ins&0xfffff000, 32)
		write = true
	case 0x6f:
		offset := signed(((ins>>31)<<20)|(((ins>>12)&255)<<12)|(((ins>>20)&1)<<11)|(((ins>>21)&1023)<<1), 21)
		value = next
		next = pc + offset
		write = true
	case 0x67:
		if f3 != 0 {
			return illegal()
		}
		value = next
		next = (a + imm) &^ 1
		write = true
	case 0x63:
		offset := signed(((ins>>31)<<12)|(((ins>>7)&1)<<11)|(((ins>>25)&63)<<5)|(((ins>>8)&15)<<1), 13)
		take := false
		switch f3 {
		case 0:
			take = a == b
		case 1:
			take = a != b
		case 4:
			take = int64(a) < int64(b)
		case 5:
			take = int64(a) >= int64(b)
		case 6:
			take = a < b
		case 7:
			take = a >= b
		default:
			return illegal()
		}
		if take {
			next = pc + offset
		}
	case 0x03:
		size := 0
		switch f3 {
		case 0, 4:
			size = 1
		case 1, 5:
			size = 2
		case 2, 6:
			size = 4
		case 3:
			size = 8
		default:
			return illegal()
		}
		clear(buf[:])
		if err := memory.Read(a+imm, buf[:size]); err != nil {
			return trap("load access", err)
		}
		value = binary.LittleEndian.Uint64(buf[:])
		if f3 < 3 {
			value = uint64(int64(value<<uint(64-size*8)) >> uint(64-size*8))
		}
		write = true
	case 0x23:
		if f3 > 3 {
			return illegal()
		}
		size := 1 << f3
		offset := signed(((ins>>25)<<5)|((ins>>7)&31), 12)
		binary.LittleEndian.PutUint64(buf[:], b)
		if err := memory.Write(a+offset, buf[:size]); err != nil {
			return trap("store access", err)
		}
	case 0x13:
		switch f3 {
		case 0:
			value = a + imm
		case 2:
			if int64(a) < int64(imm) {
				value = 1
			}
		case 3:
			if a < imm {
				value = 1
			}
		case 4:
			value = a ^ imm
		case 6:
			value = a | imm
		case 7:
			value = a & imm
		case 1:
			switch ins >> 26 {
			case 0:
				value = a << ((ins >> 20) & 63)
			case 10: // Zbs BSETI, including RV64 bit indices 32..63.
				value = a | (uint64(1) << ((ins >> 20) & 63))
			case 18: // Zbs BCLRI
				value = a &^ (uint64(1) << ((ins >> 20) & 63))
			default:
				return illegal()
			}
		case 5:
			if ins>>26 == 26 { // Legacy Zbp GREVI, including REV8.W (mask24).
				mask := (ins >> 20) & 63
				for i := uint32(0); i < 64; i++ {
					value |= ((a >> (i ^ mask)) & 1) << i
				}
				break
			}
			switch ins >> 26 {
			case 0:
				value = a >> ((ins >> 20) & 63)
			case 16:
				value = uint64(int64(a) >> ((ins >> 20) & 63))
			case 18: // Zbs BEXTI
				value = (a >> ((ins >> 20) & 63)) & 1
			default:
				return illegal()
			}
		}
		write = true
	case 0x1b:
		if f3 == 1 && ins>>26 == 2 { // Zba SLLI.UW: zero-extend before the 64-bit shift.
			value = uint64(uint32(a)) << ((ins >> 20) & 63)
			write = true
			break
		}
		if f3 == 1 && ins>>20 == 0x600 {
			value = uint64(bits.LeadingZeros32(uint32(a)))
			write = true
			break
		}
		switch f3 {
		case 0:
			value = word(a + imm)
		case 1:
			if f7 != 0 {
				return illegal()
			}
			value = word(a << rs2)
		case 5:
			switch f7 {
			case 52: // Legacy Zbp GREVIW, used by the public DPA runtime.
				// Each output bit i comes from input i XOR the immediate.
				// The 32-bit permutation is then sign-extended to XLEN.
				for i := uint32(0); i < 32; i++ {
					value |= ((a >> (i ^ rs2)) & 1) << i
				}
				value = word(value)
			case 0:
				value = word(uint64(uint32(a) >> rs2))
			case 32:
				value = word(uint64(int32(a) >> rs2))
			default:
				return illegal()
			}
		default:
			return illegal()
		}
		write = true
	case 0x33, 0x3b:
		if f7 == 48 && (f3 == 1 || f3 == 5) { // Zbb ROL/ROR and word forms.
			shift := int(b & 63)
			if op == 0x3b {
				shift = int(b & 31)
			}
			if f3 == 5 {
				shift = -shift
			}
			if op == 0x3b {
				value = word(uint64(bits.RotateLeft32(uint32(a), shift)))
			} else {
				value = bits.RotateLeft64(a, shift)
			}
			write = true
			break
		}
		if op == 0x33 && f7 == 4 && f3 == 4 { // Legacy Zbp PACK
			value = uint64(uint32(a)) | (b << 32)
			write = true
			break
		}
		if op == 0x3b && f7 == 4 && f3 == 0 { // Zba ADD.UW
			value = uint64(uint32(a)) + b
			write = true
			break
		}
		if op == 0x33 && f7 == 32 && (f3 == 4 || f3 == 6 || f3 == 7) {
			switch f3 {
			case 4: // XNOR
				value = ^(a ^ b)
			case 6: // ORN
				value = a | ^b
			case 7: // ANDN
				value = a &^ b
			}
			write = true
			break
		}
		if op == 0x33 && f7 == 5 && f3 >= 4 { // Zbb MIN[U]/MAX[U]
			less := a < b
			if f3&1 == 0 {
				less = int64(a) < int64(b)
			}
			value = b
			if less == (f3 < 6) {
				value = a
			}
			write = true
			break
		}
		if op == 0x3b && f7 == 4 && f3 == 4 && rs2 == 0 { // Zbb ZEXT.H
			value = a & 0xffff
			write = true
			break
		}
		if op == 0x3b && f7 == 4 && f3 == 4 { // Legacy PACKW (ZEXT.H when rs2 is zero).
			value = word(uint64(uint16(a)) | uint64(uint16(b))<<16)
			write = true
			break
		}
		if op == 0x3b && f7 == 20 && f3 == 1 { // Legacy BSETW
			value = word(a | (uint64(1) << (b & 31)))
			write = true
			break
		}
		if op == 0x33 && f7 == 36 && f3 == 5 { // Zbs BEXT
			value = (a >> (b & 63)) & 1
			write = true
			break
		}
		if op == 0x33 && f7 == 20 && f3 == 1 { // Zbs BSET
			value = a | (uint64(1) << (b & 63))
			write = true
			break
		}
		if f7 == 16 && (f3 == 2 || f3 == 4 || f3 == 6) {
			// Zba SH1ADD/SH2ADD/SH3ADD and their unsigned-word forms.
			if op == 0x3b {
				a = uint64(uint32(a))
			}
			value = (a << (f3 / 2)) + b
			write = true
			break
		}
		if f7 == 1 {
			var ok bool
			value, ok = multiplyDivide(f3, a, b, op == 0x3b)
			if !ok {
				return illegal()
			}
			write = true
			break
		}
		if f7 != 0 && f7 != 32 {
			return illegal()
		}
		shift := b & 63
		if op == 0x3b {
			shift = b & 31
		}
		switch f3 {
		case 0:
			if f7 == 32 {
				value = a - b
			} else {
				value = a + b
			}
		case 1:
			if f7 != 0 {
				return illegal()
			}
			value = a << shift
		case 2:
			if f7 != 0 || op == 0x3b {
				return illegal()
			}
			if int64(a) < int64(b) {
				value = 1
			}
		case 3:
			if f7 != 0 || op == 0x3b {
				return illegal()
			}
			if a < b {
				value = 1
			}
		case 4:
			if f7 != 0 || op == 0x3b {
				return illegal()
			}
			value = a ^ b
		case 5:
			if op == 0x3b {
				if f7 == 32 {
					value = uint64(int32(a) >> shift)
				} else {
					value = uint64(uint32(a) >> shift)
				}
			} else {
				if f7 == 32 {
					value = uint64(int64(a) >> shift)
				} else {
					value = a >> shift
				}
			}
		case 6:
			if f7 != 0 || op == 0x3b {
				return illegal()
			}
			value = a | b
		case 7:
			if f7 != 0 || op == 0x3b {
				return illegal()
			}
			value = a & b
		}
		if op == 0x3b {
			value = word(value)
		}
		write = true
	case 0x0f:
		// This interpreter has no instruction cache or deferred memory operations.
		if (f3 != 0 && f3 != 1) || rd != 0 || rs1 != 0 || (f3 == 1 && ins>>20 != 0) || (f3 == 0 && ins>>28 != 0) {
			return illegal()
		}
	case 0x0b:
		// Public DPACC FXPRCP encoding: funct7=3, rs2=0, funct3=0.
		if ins>>25 != 3 || rs2 != 0 || f3 != 0 {
			return illegal()
		}
		var err error
		value, err = reciprocalQ16(t.X[rs1])
		if err != nil {
			return trap("fixed-point reciprocal", err)
		}
		write = true
	case 0x73:
		// Read-only CSRRS/CSRRC (and immediate forms with zero mask).
		// No writes to TIME or access to other CSRs are implied.
		if ins>>20 == 0xc01 && rs1 == 0 && (f3 == 2 || f3 == 3 || f3 == 6 || f3 == 7) {
			clock, ok := memory.(interface{ readTime() (uint64, error) })
			if !ok {
				return trap("time access", ErrPermission)
			}
			var err error
			value, err = clock.readTime()
			write = true
			if err != nil {
				return trap("time access", err)
			}
			break
		}
		if ins == 0x73 {
			return trap("environment call", nil)
		}
		if ins == 0x100073 {
			return trap("breakpoint", nil)
		}
		return illegal()
	default:
		return illegal()
	}
	if write && rd != 0 {
		t.X[rd] = value
	}
	t.PC = next
	t.Retired++
	return nil
}
