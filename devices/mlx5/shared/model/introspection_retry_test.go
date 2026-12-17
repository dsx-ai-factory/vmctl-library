//go:build !connectx9

// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"errors"
	"slices"
	"testing"

	"github.com/NVIDIA/vmctl/devices/mlx5/shared/introspection"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/queue"
)

type pairedIntrospection struct {
	manager, host introspection.Channel
	reads         []uint64
	cancelled     int
}

func (b *pairedIntrospection) IntrospectionReady() bool { return b.manager.Ready() }
func (b *pairedIntrospection) ReadIntrospection(a uint64, dst []byte) error {
	return b.manager.Read(a, dst)
}
func (b *pairedIntrospection) CancelIntrospection() { b.cancelled++; b.manager.CancelRead() }
func (b *pairedIntrospection) exchange() {
	b.manager.Poll(func(w []byte) bool { b.host.Receive(w); return true })
	b.host.Poll(func(w []byte) bool { b.manager.Receive(w); return true })
}

func introspectionRetryFixture(t *testing.T) (*Model, *memory, *pairedIntrospection, [2]uint32, uint32) {
	t.Helper()
	m, mem, owner, uar, sq, key, _, mid := counterASOFixture(t)
	m.embedded, m.eswitchManager = true, true
	b := &pairedIntrospection{}
	b.manager.Manager = true
	b.manager.Bind(9)
	b.host.Bind(9)
	b.host.ReadMemory = func(a uint64, dst []byte) error {
		b.reads = append(b.reads, a)
		for i := range dst {
			dst[i] = byte(a + uint64(i))
		}
		return nil
	}
	m.ConfigureIntrospection(b)
	obj := m.objects[resourceKey{0x904, sq}]
	pd, cq := get32(obj.context[48:], "wq", "pd"), get32(obj.context, "sqc", "cqn")
	var ids [2]uint32
	for i := range ids {
		ids[i] = addHostCopyQP(t, m, owner, uar, pd, cq, mid, uint64(i))
		postIntrospectionRead(mem, ids[i], i, 0, key, retryCrossingKey(t, m, owner, pd), uint64(0x100+i*0x100), uint64(0x100000300+i*16))
	}
	return m, mem, b, ids, cq
}

func postIntrospectionRead(mem *memory, id uint32, slot, index int, local, remote uint32, address, dest uint64) {
	w := mem.data[0x60000+slot*512+index*64:][:64]
	clear(w)
	binary.BigEndian.PutUint32(w, uint32(index)<<8|0x10)
	binary.BigEndian.PutUint32(w[4:], id<<8|3)
	w[11] = 8
	binary.BigEndian.PutUint64(w[16:], address)
	binary.BigEndian.PutUint32(w[24:], remote)
	binary.BigEndian.PutUint32(w[32:], 8)
	binary.BigEndian.PutUint32(w[36:], local)
	binary.BigEndian.PutUint64(w[40:], dest)
	binary.BigEndian.PutUint32(mem.data[0x64004+slot*8:], uint32(index+1))
}

func TestIntrospectionCopyQueuesRetainResultsAndTakeTurns(t *testing.T) {
	m, mem, backend, ids, cq := introspectionRetryFixture(t)
	key := binary.BigEndian.Uint32(mem.data[0x60024:])
	postIntrospectionRead(mem, ids[0], 0, 1, key, binary.BigEndian.Uint32(mem.data[0x60018:]), 0x110, 0x100000320)
	if err := m.pumpRDMA(); err != nil {
		t.Fatal(err)
	}
	backend.exchange() // First queue's result is complete but unconsumed.
	if err := m.pumpHostCopy(ids[1], m.rdmaQPs[ids[1]]); !errors.Is(err, queue.ErrReceive) {
		t.Fatal("competing queue bypassed pending read", err)
	}
	for range 6 {
		if err := m.pumpRDMA(); err != nil {
			t.Fatal(err)
		}
		backend.exchange()
	}
	if !slices.Equal(backend.reads, []uint64{0x100, 0x200, 0x110}) || m.cqs[cq].producer != 3 {
		t.Fatalf("unfair or repeated reads: %x completions %d", backend.reads, m.cqs[cq].producer)
	}
	for i, offset := range []int{0x60300, 0x60310, 0x60320} {
		base := []byte{0, 0, 0x10}[i]
		for j, got := range mem.data[offset : offset+8] {
			if got != base+byte(j) {
				t.Fatalf("destination %d byte %d = %x", i, j, got)
			}
		}
	}
	if m.introspectionCopy != nil {
		t.Fatal("completed queue retained channel lease")
	}
}

func TestIntrospectionAbandonedCopyReleasesChannel(t *testing.T) {
	for _, action := range []string{"remove", "stop", "destroy", "qp-reset", "reset", "backend"} {
		t.Run(action, func(t *testing.T) {
			m, _, backend, ids, _ := introspectionRetryFixture(t)
			if err := m.pumpRDMA(); err != nil {
				t.Fatal(err)
			}
			backend.exchange()
			switch action {
			case "remove":
				delete(m.rdmaQPs, ids[0])
			case "stop":
				m.rdmaQPs[ids[0]].retired = true
			case "qp-reset":
				m.rdmaQPs[ids[0]].state = 0
			case "destroy":
				qp := m.rdmaQPs[ids[0]]
				mustCommand(t, m, 0x501, resourceIn(qp.dpaOwner, ids[0]))
			case "reset":
				m.Reset()
			case "backend":
				m.ConfigureIntrospection(nil)
			}
			if action == "reset" || action == "backend" {
				if backend.cancelled != 1 || m.introspectionCopy != nil {
					t.Fatal("reset retained channel lease")
				}
				return
			}
			for range 3 {
				if err := m.pumpRDMA(); err != nil {
					t.Fatal(err)
				}
				backend.exchange()
			}
			if backend.cancelled == 0 || m.rdmaQPs[ids[1]].localCopy.Consumer() != 1 {
				t.Fatal("abandoned queue blocked another reader")
			}
		})
	}
}

func retryCrossingKey(t *testing.T, m *Model, owner uint16, pd uint32) uint32 {
	t.Helper()
	in := steeringRequest(owner, 272)
	for name, value := range map[string]uint64{"access_mode_1_0": 2, "access_mode_4_2": 1, "lr": 1, "rr": 1, "qpn": 0xffffff, "pd": uint64(pd), "mkey_7_0": 0x41, "len": 1 << 32, "crossing_target_vhca_id": 1, "translations_octword_size": uint64(m.introspectionKey())} {
		set(in[16:80], "mkc", name, value)
	}
	return mustCommand(t, m, 0x200, in)<<8 | 0x41
}

func TestIntrospectionFailedReadReleasesLeaseAndCompletes(t *testing.T) {
	m, _, backend, ids, cq := introspectionRetryFixture(t)
	if err := m.pumpRDMA(); err != nil {
		t.Fatal(err)
	}
	// The real channel returns ErrUnavailable on deadline or host DMA failure.
	backend.host.ReadMemory = func(uint64, []byte) error { return introspection.ErrUnavailable }
	backend.exchange()
	if err := m.pumpRDMA(); err != nil {
		t.Fatal("failed read stopped device pump", err)
	}
	if !m.rdmaQPs[ids[0]].retired || m.cqs[cq].producer != 1 || m.introspectionCopy == m.rdmaQPs[ids[0]] {
		t.Fatal("failed read retained lease or missed error completion")
	}
	backend.host.ReadMemory = func(_ uint64, dst []byte) error { clear(dst); return nil }
	for range 3 {
		backend.exchange()
		if err := m.pumpRDMA(); err != nil {
			t.Fatal(err)
		}
	}
	if m.cqs[cq].producer != 2 || m.rdmaQPs[ids[1]].localCopy.Consumer() != 1 || m.introspectionCopy != nil {
		t.Fatal("failed read blocked next queue")
	}
	if err := backend.manager.CheckpointReady(); err != nil {
		t.Fatal("failed read blocked checkpoint", err)
	}
}
