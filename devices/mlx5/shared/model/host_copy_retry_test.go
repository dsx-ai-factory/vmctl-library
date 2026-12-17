// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"errors"
	"fmt"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
	"testing"
)

// Allocate disjoint SQ and doorbell ranges in the fixture's registered UMEM.
func addHostCopyQP(t *testing.T, m *Model, owner uint16, uar, pd, cq, mid uint32, slot uint64) uint32 {
	t.Helper()
	in := steeringRequest(owner, 272)
	binary.BigEndian.PutUint32(in[28:], pd)
	binary.BigEndian.PutUint32(in[36:], uar)
	in[34], in[196], in[232], in[268] = 2<<3, 3, 0x10, 0x80
	binary.BigEndian.PutUint32(in[148:], cq)
	binary.BigEndian.PutUint32(in[252:], mid)
	binary.BigEndian.PutUint32(in[264:], mid)
	binary.BigEndian.PutUint64(in[256:], slot*512)
	binary.BigEndian.PutUint64(in[184:], 4096+slot*8)
	id := mustCommand(t, m, 0x500, in)
	for op := uint16(0x502); op <= 0x504; op++ {
		in := steeringRequest(owner, 464)
		binary.BigEndian.PutUint32(in[8:], id)
		switch op {
		case 0x502:
			in[26] = 0x18
		case 0x503:
			in[32], in[48], in[172] = 0x7e, 0x80, 0x12
			binary.BigEndian.PutUint32(in[44:], id)
		case 0x504:
			in[56], in[138] = 0xa0, 0xe0
		}
		ownerStatus(t, m, op, in, 16, 0)
	}
	return id
}

func TestHostCopyRejectedWQERetriesAfterCQCredit(t *testing.T) {
	m, mem, owner, uar, sq, _, _, mid := counterASOFixture(t)
	obj := m.objects[resourceKey{0x904, sq}]
	pd, cq := get32(obj.context[48:], "wq", "pd"), get32(obj.context, "sqc", "cqn")
	id := addHostCopyQP(t, m, owner, uar, pd, cq, mid, 0)
	mem.data[0x60003] = 0xff // Unsupported opcode in the first WQE.
	binary.BigEndian.PutUint32(mem.data[0x64004:], 1)
	c := m.cqs[cq]
	c.producer = 1 << c.ring.LogSize
	binary.BigEndian.PutUint32(mem.data[c.doorbell:], 0)
	m.SetNotifier(&eventCount{})
	t.Cleanup(func() {
		if m.rdmaRetry != nil {
			m.rdmaRetry.Stop()
		}
	})
	if err := m.pumpRDMA(); err != nil {
		t.Fatal(err)
	}
	if m.rdmaQPs[id].retired || m.rdmaRetry == nil || c.producer != 1<<c.ring.LogSize {
		t.Fatal("full CQ lost pending rejection or failed to arm retry")
	}
	before := c.producer
	binary.BigEndian.PutUint32(mem.data[c.doorbell:], before)
	if err := m.pumpRDMA(); err != nil || !m.rdmaQPs[id].retired || c.producer != before+1 {
		t.Fatalf("rejection after CQ credit: producer %d error %v", c.producer, err)
	}
	if err := m.pumpRDMA(); err != nil || c.producer != before+1 {
		t.Fatal("repeated rejection completion", err)
	}
}

func TestHostCopyRejectFlushesFollowingWorkWithCreditRetry(t *testing.T) {
	m, mem, owner, uar, sq, key, _, mid := counterASOFixture(t)
	obj := m.objects[resourceKey{0x904, sq}]
	pd, cq := get32(obj.context[48:], "wq", "pd"), get32(obj.context, "sqc", "cqn")
	id := addHostCopyQP(t, m, owner, uar, pd, cq, mid, 0)
	q := m.rdmaQPs[id]
	mem.data[0x60003] = 0xff
	// Valid unsignaled read following the invalid WQE must flush, never execute.
	post := mem.data[0x60040:0x60080]
	clear(post)
	post[2], post[3] = 1, 0x10
	binary.BigEndian.PutUint32(post[4:], id<<8|3)
	binary.BigEndian.PutUint64(post[16:], 0x100000300)
	binary.BigEndian.PutUint32(post[24:], key)
	binary.BigEndian.PutUint32(post[32:], 4)
	binary.BigEndian.PutUint32(post[36:], key)
	binary.BigEndian.PutUint64(post[40:], 0x100000308)
	copy(mem.data[0x60300:], "copy")
	copy(mem.data[0x60308:], "keep")
	binary.BigEndian.PutUint32(mem.data[0x64004:], 2)
	c := m.cqs[cq]
	c.producer = 1<<c.ring.LogSize - 1
	binary.BigEndian.PutUint32(mem.data[c.doorbell:], 0)
	if err := m.pumpRDMA(); err != nil {
		t.Fatal(err)
	}
	if !q.retired || q.consumer != 1 || c.producer != 1<<c.ring.LogSize {
		t.Fatal("error did not retain flush work")
	}
	// Preserve a flush waiting for CQ credit across checkpoint/restore.
	processes, err := dpa.NewProcesses(8, 256, 64<<20, 512<<20)
	if err != nil {
		t.Fatal(err)
	}
	m.dpaProcesses = processes
	if err := m.Freeze(t.Context()); err != nil {
		t.Fatal(err)
	}
	state, err := m.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	restored := checkpointTarget(t, m, mem)
	if err := restored.Deserialize(state); err != nil {
		t.Fatal(err)
	}
	if err := restored.Resume(t.Context()); err != nil {
		t.Fatal(err)
	}
	m = restored
	q = m.rdmaQPs[id]
	c = m.cqs[cq]
	binary.BigEndian.PutUint32(mem.data[c.doorbell:], c.producer)
	if err := m.pumpRDMA(); err != nil {
		t.Fatal(err)
	}
	if q.consumer != 2 || c.producer != 1<<c.ring.LogSize+1 || string(mem.data[0x60308:0x6030c]) != "keep" {
		t.Fatal("following WQE executed or failed to flush")
	}
	// The wrapped CQE is a flush error even though the WQE was unsignaled.
	if mem.data[0x40000+55] != 5 || mem.data[0x40000+63]&0xf0 != 0xd0 {
		t.Fatal("missing flush CQE")
	}
	before := c.producer
	if err := m.pumpRDMA(); err != nil || c.producer != before {
		t.Fatal("duplicate flush", err)
	}
}

func TestHostCopyErrorCQERetriesEQNotification(t *testing.T) {
	for _, phase := range []string{"reject", "flush"} {
		for _, count := range []uint32{1, 2} {
			t.Run(fmt.Sprintf("%s/%d-wqes", phase, count), func(t *testing.T) {
				m, mem, owner, uar, sq, _, _, mid := counterASOFixture(t)
				obj := m.objects[resourceKey{0x904, sq}]
				pd, cqn := get32(obj.context[48:], "wq", "pd"), get32(obj.context, "sqc", "cqn")
				id := addHostCopyQP(t, m, owner, uar, pd, cqn, mid, 0)
				q := m.rdmaQPs[id]
				q.retired = phase == "flush"
				mem.data[0x60003], mem.data[0x60043] = 0xff, 0xff
				binary.BigEndian.PutUint32(mem.data[0x64004:], count)
				cq := m.cqs[cqn]
				cq.armed = true
				eqID := byte(get(cq.context[:], "cqc", "c_eqn_or_apu_element"))
				eq := m.eqs[eqID]
				eq.producer = 1 << eq.LogSize
				before := eq.producer
				m.SetNotifier(&eventCount{})
				t.Cleanup(m.stopCheckpointTimers)

				if err := m.pumpRDMA(); err != nil {
					t.Fatalf("committed CQE notification stopped pump: %v", err)
				}
				if cq.producer != 1 || q.consumer != 1 || !q.retired {
					t.Fatal("error completion did not commit exactly once")
				}
				if !cq.pendingNotification || !cq.armed || m.rdmaRetry == nil {
					t.Fatal("EQ backpressure lost notification or scheduled queue retry")
				}
				// Credit recovery retries only the EQ event, never the committed CQE.
				m.armEQ(eq.uar, uint32(eqID)<<24|1, false)
				if eq.producer != before+1 || cq.armed || cq.pendingNotification || cq.producer != 1 || q.consumer != 1 {
					t.Fatal("returning EQ credit lost notification or repeated completion")
				}
				if err := m.pumpRDMA(); err != nil {
					t.Fatal(err)
				}
				if cq.producer != count || q.consumer != count || m.rdmaRetry != nil {
					t.Fatal("retry duplicated completion or failed to flush remaining work")
				}
				for i := uint32(0); i < count; i++ {
					event := mem.data[0x40000+i*64:][:64]
					syndrome := byte(5)
					if phase == "reject" && i == 0 {
						syndrome = 4
					}
					if event[55] != syndrome || event[63]&0xf0 != 0xd0 || binary.BigEndian.Uint16(event[60:]) != uint16(i) {
						t.Fatal("wrong error completion", i, event)
					}
				}
				if err := m.pumpRDMA(); err != nil || cq.producer != count || eq.producer != before+1 {
					t.Fatal("idle pump repeated a CQE or EQ event", err)
				}
			})
		}
	}
}

func TestHostCopyErrorCQEPublicationFailureDoesNotAdvance(t *testing.T) {
	for _, phase := range []string{"reject", "flush"} {
		t.Run(phase, func(t *testing.T) {
			m, mem, owner, uar, sq, _, _, mid := counterASOFixture(t)
			obj := m.objects[resourceKey{0x904, sq}]
			pd, cqn := get32(obj.context[48:], "wq", "pd"), get32(obj.context, "sqc", "cqn")
			id := addHostCopyQP(t, m, owner, uar, pd, cqn, mid, 0)
			q := m.rdmaQPs[id]
			q.retired = phase == "flush"
			mem.data[0x60003] = 0xff
			binary.BigEndian.PutUint32(mem.data[0x64004:], 1)
			mem.failWrite = 0x40000
			cq := m.cqs[cqn]
			if err := m.pumpRDMA(); !errors.Is(err, errMemory) {
				t.Fatal("CQ DMA failure was hidden", err)
			}
			if cq.producer != 0 || q.consumer != 0 || cq.pendingNotification || q.retired != (phase == "flush") {
				t.Fatal("unpublished CQE advanced queue state or retained a notification")
			}
			mem.failWrite = ^uint64(0)
			if err := m.pumpRDMA(); err != nil {
				t.Fatal(err)
			}
			if cq.producer != 1 || q.consumer != 1 || !q.retired {
				t.Fatal("publication failure did not recover")
			}
		})
	}
}
