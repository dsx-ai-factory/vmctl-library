// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package transport

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"
)

type atomicTestMemory struct {
	*testMemory
	allowed    bool
	operations int
}

func (m *atomicTestMemory) Atomic(pd, key uint32, address, compare, swapAdd uint64, add bool) (uint64, error) {
	if !m.allowed || address&7 != 0 {
		return 0, errors.New("atomic access denied")
	}
	if err := m.Validate(pd, key, address, 8, RemoteWrite); err != nil {
		return 0, err
	}
	old := binary.LittleEndian.Uint64(m.data[address:])
	if add {
		binary.LittleEndian.PutUint64(m.data[address:], old+swapAdd)
	} else if old == compare {
		binary.LittleEndian.PutUint64(m.data[address:], swapAdd)
	}
	m.operations++
	return old, nil
}

func atomicPair(t *testing.T) (*Engine, *Engine, *testMemory, *atomicTestMemory) {
	t.Helper()
	a, b, ma, mb := pair(t, RC)
	memory := &atomicTestMemory{testMemory: mb, allowed: true}
	b.memory = memory
	c, err := b.QP(4)
	if err != nil {
		t.Fatal(err)
	}
	c.RemoteAtomic = true
	if err := b.ModifyQP(c); err != nil {
		t.Fatal(err)
	}
	return a, b, ma, memory
}

func TestAtomicRequestsResultsAndDuplicateSuppression(t *testing.T) {
	a, b, ma, mb := atomicPair(t)
	const initial = uint64(0x0102030405060708)
	binary.LittleEndian.PutUint64(mb.data[64:], initial)
	for i, tc := range []struct {
		op                          Operation
		compare, operand, old, next uint64
	}{
		{CompareSwap, initial, 17, initial, 17},
		{CompareSwap, 18, 99, 17, 17},
		{FetchAdd, 0, ^uint64(0) - 16, 17, 0},
		{FetchAdd, 0, 9, 0, 9},
	} {
		r := SendRequest{WorkID: uint64(i + 1), Operation: tc.op, RemoteAddress: 64, RemoteKey: 12, Compare: tc.compare, SwapAdd: tc.operand, SGEs: []SGE{{Address: 32, Length: 8, Key: 11}}, Signaled: true}
		if err := a.PostSend(3, r); err != nil {
			t.Fatal(err)
		}
		request := packet(t, a)
		if err := b.Receive(request); err != nil {
			t.Fatal(err)
		}
		response := packet(t, b)
		if response.Opcode != OpAtomicACK || response.AtomicResult != tc.old {
			t.Fatalf("response: %+v", response)
		}
		// A lost response must not cause a retried fetch-and-add to run twice.
		if err := b.Receive(request); err != nil {
			t.Fatal(err)
		}
		retried := packet(t, b)
		if retried.AtomicResult != tc.old || mb.operations != i+1 {
			t.Fatal("duplicate atomic mutated memory or returned a new value")
		}
		if got := binary.LittleEndian.Uint64(mb.data[64:]); got != tc.next {
			t.Fatalf("remote value %x; want %x", got, tc.next)
		}
		if err := a.Receive(retried); err != nil {
			t.Fatal(err)
		}
		if got := binary.LittleEndian.Uint64(ma.data[32:]); got != tc.old {
			t.Fatalf("result %x; want %x", got, tc.old)
		}
		c, ok := a.NextCompletion()
		if !ok || c.Status != Success || c.Operation != tc.op || c.WorkID != r.WorkID {
			t.Fatalf("completion: %+v %v", c, ok)
		}
		if err := a.Receive(response); err != nil {
			t.Fatal(err)
		}
		if _, ok := a.NextCompletion(); ok {
			t.Fatal("duplicate response completed twice")
		}
	}
}

func TestAtomicAccessFailuresNeverModifyMemory(t *testing.T) {
	for _, kind := range []string{"qp", "permission", "key", "range", "alignment"} {
		t.Run(kind, func(t *testing.T) {
			a, b, _, mb := atomicPair(t)
			before := bytes.Clone(mb.data)
			if err := a.PostSend(3, SendRequest{Operation: FetchAdd, RemoteAddress: 64, RemoteKey: 12, SwapAdd: 1, SGEs: []SGE{{Length: 8, Key: 11}}, Signaled: true}); err != nil {
				t.Fatal(err)
			}
			p := packet(t, a)
			switch kind {
			case "qp":
				b.qps[4].config.RemoteAtomic = false
			case "permission":
				mb.allowed = false
			case "key":
				p.RemoteKey = 999
			case "range":
				p.RemoteAddress = uint64(len(mb.data))
			case "alignment":
				p.RemoteAddress++
			}
			if err := b.Receive(p); err == nil {
				t.Fatal("invalid atomic succeeded")
			}
			if !bytes.Equal(before, mb.data) || mb.operations != 0 {
				t.Fatal("rejected atomic modified memory")
			}
			if err := a.Receive(packet(t, b)); err != nil {
				t.Fatal(err)
			}
			c, ok := a.NextCompletion()
			if !ok || c.Status == Success {
				t.Fatalf("missing failure completion: %+v", c)
			}
		})
	}
}

func TestAtomicResultAndAddressValidation(t *testing.T) {
	for _, tc := range []struct {
		length  uint32
		address uint64
	}{{0, 64}, {7, 64}, {16, 64}, {8, 65}} {
		a, _, _, _ := atomicPair(t)
		if err := a.PostSend(3, SendRequest{Operation: FetchAdd, RemoteAddress: tc.address, RemoteKey: 12, SGEs: []SGE{{Length: tc.length, Key: 11}}}); err == nil {
			t.Fatalf("accepted invalid atomic %+v", tc)
		}
		if len(a.qps[3].sends) != 0 {
			t.Fatal("invalid atomic consumed queue capacity")
		}
	}
}
