// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package queue

import (
	"encoding/binary"
	"encoding/hex"
	"testing"
)

func TestCopyQueueRetryAndValidation(t *testing.T) {
	base, mem := sendFixture()
	w := mem[4096:4160]
	clear(w)
	binary.BigEndian.PutUint32(w, 1<<24|0x32)
	binary.BigEndian.PutUint32(w[4:], 7<<8|4)
	w[11] = 8
	binary.BigEndian.PutUint32(w[32:], 5)
	binary.BigEndian.PutUint32(w[36:], 0x123)
	binary.BigEndian.PutUint64(w[40:], 128)
	binary.BigEndian.PutUint32(w[48:], 5)
	binary.BigEndian.PutUint32(w[52:], 0x456)
	binary.BigEndian.PutUint64(w[56:], 256)
	copies, completions := 0, 0
	blocked := true
	q := CopyQueue{QPN: 7, PD: 9, Ring: base.Ring, Copy: func(sk uint32, sa uint64, dk uint32, da uint64, n uint32) error {
		if sk != 0x123 || dk != 0x456 || sa != 128 || da != 256 || n != 5 {
			t.Fatal(sk, dk, sa, da, n)
		}
		copies++
		copy(mem[da:da+uint64(n)], mem[sa:sa+uint64(n)])
		return nil
	}, Complete: func(counter uint16, opcode byte) error {
		if counter != 0 || opcode != 0x32 {
			t.Fatal(counter, opcode)
		}
		if blocked {
			return fault
		}
		completions++
		return nil
	}}
	for _, offset := range []int{0, 3, 7, 8, 11, 12, 16, 31, 32, 48} {
		saved := w[offset]
		w[offset] ^= 0x80
		if err := q.Submit(mem, 1); err == nil || copies != 0 || q.Consumer() != 0 {
			t.Fatal("accepted malformed copy", offset, err)
		}
		w[offset] = saved
	}
	if err := q.Submit(mem, 1); err != fault || copies != 1 || q.Consumer() != 0 {
		t.Fatal(err, copies)
	}
	clear(w)
	copy(mem[128:], "other")
	blocked = false
	if err := q.Submit(mem, 1); err != nil || copies != 1 || completions != 1 || q.Consumer() != 1 || string(mem[256:261]) != "hello" {
		t.Fatal(err, copies, completions)
	}
	if err := q.Submit(mem, 1); err != nil || copies != 1 || completions != 1 {
		t.Fatal(err)
	}
	if err := q.Submit(mem, 6); err == nil {
		t.Fatal("accepted producer beyond ring")
	}
}

// Captured by executing public FlexIO26.01.3154 flexio_memcpy under Unicorn
// with synthetic resources. Public lib SHA is recorded alongside the capture
// in the integration artifacts; no firmware or patched vendor code runs.
func TestPublicFlexIOLocalCopyWQE(t *testing.T) {
	w, err := hex.DecodeString("01000032000007040000000800000000000000000000000000000000000000000000000400000123000000000200500000000004000004560000000100000080")
	if err != nil {
		t.Fatal(err)
	}
	base, m := sendFixture()
	copy(m[4096:], w)
	copied, completed := false, false
	q := CopyQueue{QPN: 7, PD: 9, Ring: base.Ring,
		Copy: func(sk uint32, sa uint64, dk uint32, da uint64, n uint32) error {
			if sk != 0x123 || sa != 0x2005000 || dk != 0x456 || da != 0x100000080 || n != 4 {
				t.Fatal(sk, sa, dk, da, n)
			}
			copied = true
			return nil
		},
		Complete: func(counter uint16, op byte) error {
			if !copied || counter != 0 || op != 0x32 {
				t.Fatal("early/wrong completion")
			}
			completed = true
			return nil
		},
	}
	if err := q.Submit(m, 1); err != nil || !completed {
		t.Fatal(err, completed)
	}
}

func TestLocalRDMAQueueUMRAndCompletionRetry(t *testing.T) {
	base, mem := sendFixture()
	// Unsignaled nine-segment UMR occupies three WQEBBs, followed by a read.
	clear(mem[4096:4352])
	umr := mem[4096:4240]
	umr[3] = 0x25
	binary.BigEndian.PutUint32(umr[4:], 7<<8|9)
	read := mem[4288:4352]
	read[2] = 3
	read[3] = 0x10
	binary.BigEndian.PutUint32(read[4:], 7<<8|3)
	read[11] = 8
	binary.BigEndian.PutUint64(read[16:], 512)
	binary.BigEndian.PutUint32(read[24:], 0x456)
	binary.BigEndian.PutUint32(read[32:], 8)
	binary.BigEndian.PutUint32(read[36:], 0x123)
	binary.BigEndian.PutUint64(read[40:], 256)
	updates, copies, completions := 0, 0, 0
	blocked := true
	q := CopyQueue{QPN: 7, PD: 9, Ring: base.Ring, Copy: func(uint32, uint64, uint32, uint64, uint32) error {
		t.Fatal("FlexIO callback used for RDMA")
		return nil
	},
		Update: func(w []byte) error {
			updates++
			if len(w) != 144 || w[3] != 0x25 {
				t.Fatal("invalid UMR payload")
			}
			return nil
		},
		RDMA: func(read bool, lk uint32, la uint64, rk uint32, ra uint64, n uint32) error {
			copies++
			if !read || lk != 0x123 || la != 256 || rk != 0x456 || ra != 512 || n != 8 {
				t.Fatal("incorrect RDMA mapping")
			}
			return nil
		},
		Complete: func(counter uint16, opcode byte) error {
			if counter != 3 || opcode != 0x10 {
				t.Fatal("incorrect completion", counter, opcode)
			}
			if blocked {
				return fault
			}
			completions++
			return nil
		}}
	q.Ring.LogSize = 2
	if err := q.Submit(mem, 4); err != fault {
		t.Fatal("expected completion backpressure", err)
	}
	if updates != 1 || copies != 1 || completions != 0 {
		t.Fatal(updates, copies, completions)
	}
	state, err := EncodeCheckpointCopyQueue(nil, q)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := DecodeCheckpointCopyQueue(nil, state)
	if err != nil {
		t.Fatal(err)
	}
	restored.BindCheckpointRuntime(&q)
	q = restored
	blocked = false
	if err := q.Submit(mem, 4); err != nil {
		t.Fatal(err)
	}
	if updates != 1 || copies != 1 || completions != 1 || q.Consumer() != 4 {
		t.Fatal("repeated work or wrong consumer")
	}
}

// Change the guest header immediately after its first DMA read. The update
// callback must receive exactly the control block that passed validation.
type changingCopyMemory struct {
	sendMemory
	address uint64
	reads   int
}

func (m *changingCopyMemory) Read(a uint64, dst []byte) error {
	if err := m.sendMemory.Read(a, dst); err != nil {
		return err
	}
	if a == m.address {
		m.reads++
		m.sendMemory[a+3] = 0xff
	}
	return nil
}

func TestCopyQueueUMRKeepsValidatedHeaderAcrossWrap(t *testing.T) {
	base, mem := sendFixture()
	clear(mem[4096:4352])
	// Begin at the last block. The remainder wraps to the first block.
	first := mem[4288:4352]
	first[2], first[3] = 3, 0x25
	binary.BigEndian.PutUint32(first[4:], 7<<8|9)
	first[11] = 8
	mem[4096] = 0x42
	mem[4160] = 0x43
	changing := &changingCopyMemory{sendMemory: mem, address: 4288}
	updated, completed := false, false
	q := CopyQueue{QPN: 7, Ring: base.Ring, consumer: 3,
		Copy: func(uint32, uint64, uint32, uint64, uint32) error { t.Fatal("unexpected copy"); return nil },
		Update: func(w []byte) error {
			if len(w) != 144 || w[2] != 3 || w[3] != 0x25 || w[7] != 9 || w[64] != 0x42 || w[128] != 0x43 {
				t.Fatalf("unvalidated or incorrect update: %x", w)
			}
			updated = true
			return nil
		},
		Complete: func(counter uint16, opcode byte) error {
			if counter != 3 || opcode != 0x25 {
				t.Fatal(counter, opcode)
			}
			completed = true
			return nil
		},
	}
	if err := q.Submit(changing, 6); err != nil {
		t.Fatal(err)
	}
	if !updated || !completed || changing.reads != 1 || q.Consumer() != 6 {
		t.Fatal("incorrect update/completion", updated, completed, changing.reads, q.Consumer())
	}
}
