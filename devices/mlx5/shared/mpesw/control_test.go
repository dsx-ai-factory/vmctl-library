// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package mpesw

import (
	"bytes"
	"encoding/binary"
	"testing"
)

type backend struct {
	ready, active, native            bool
	activateStatus, deactivateStatus byte
	creates, destroys, resets        int
}

func (b *backend) Ready() bool { return b.ready }
func (b *backend) Activate(native bool) byte {
	b.creates++
	if b.activateStatus == 0 {
		b.active, b.native = true, native
	}
	return b.activateStatus
}
func (b *backend) Deactivate() byte {
	b.destroys++
	if b.deactivateStatus == 0 {
		b.active = false
	}
	return b.deactivateStatus
}
func (b *backend) Reset() { b.resets++; b.active = false }
func request(op uint16) []byte {
	in := make([]byte, 16)
	binary.BigEndian.PutUint16(in, op)
	if op == Create {
		in[8], in[10] = 0x80, 2
	}
	return in
}
func command(t *testing.T, c *Controller, op uint16, want byte) []byte {
	t.Helper()
	out := bytes.Repeat([]byte{0xa5}, 16)
	if status := c.Command(op, request(op), out); status != want {
		t.Fatalf("opcode %#x: status %#x want %#x", op, status, want)
	}
	return out
}
func TestBackendLifecycleAndRollback(t *testing.T) {
	b := &backend{ready: true, activateStatus: 0xf}
	c := New(b)
	if out := command(t, c, Query, 0); !bytes.Equal(out[8:], make([]byte, 8)) {
		t.Fatal("inactive query")
	}
	command(t, c, Create, 0xf)
	if c.active || b.active {
		t.Fatal("failed create published active state")
	}
	b.activateStatus = 0
	command(t, c, Create, 0)
	if !b.active || !b.native {
		t.Fatal("activation not forwarded")
	}
	out := command(t, c, Query, 0)
	if !bytes.Equal(out[8:], []byte{0x80, 0, 2, 1, 0, 0, 0, 0}) {
		t.Fatalf("query layout %x", out)
	}
	command(t, c, Create, 6)
	if b.creates != 2 {
		t.Fatal("duplicate create reached backend")
	}
	b.deactivateStatus = 6
	command(t, c, Destroy, 6)
	if !b.active || !c.active {
		t.Fatal("failed destroy lost active state")
	}
	b.deactivateStatus = 0
	command(t, c, Destroy, 0)
	command(t, c, Destroy, 5)
	if c.active || b.active {
		t.Fatal("destroy retained forwarding")
	}
}
func TestLostPeerRevokesStateAndResetAllowsRecreate(t *testing.T) {
	b := &backend{ready: true}
	c := New(b)
	command(t, c, Create, 0)
	b.ready = false
	command(t, c, Query, 4)
	if c.active || b.active || b.resets != 1 {
		t.Fatal("peer loss retained forwarding")
	}
	b.ready = true
	command(t, c, Create, 0)
	c.Reset()
	if c.active || b.active || b.resets != 2 {
		t.Fatal("reset retained forwarding")
	}
	command(t, c, Create, 0)
}
func TestMalformedRequestsHaveNoSideEffects(t *testing.T) {
	b := &backend{ready: true}
	c := New(b)
	command(t, c, Create, 0)
	for _, op := range []uint16{Create, Query, Destroy} {
		for offset := 2; offset < 16; offset++ {
			if op == Query && offset < 4 {
				continue
			} // Caller authorizes read-only UID.
			in := request(op)
			if op == Create && offset == 8 {
				in[offset] |= 1
			} else if op == Create && offset == 10 {
				in[offset] = 1
			} else {
				in[offset] = 1
			}
			if got := c.Command(op, in, make([]byte, 16)); got != 3 {
				t.Fatalf("op %#x byte%d got %#x", op, offset, got)
			}
			if !b.active || !c.active || b.creates != 1 || b.destroys != 0 {
				t.Fatal("bad request mutated backend")
			}
		}
	}
	for _, op := range []uint16{Modify, CreateVport, DestroyVport} {
		command(t, c, op, 2)
	}
	for size := 0; size < 16; size++ {
		if got := c.Command(Create, request(Create)[:size], make([]byte, 16)); got != 0x50 {
			t.Fatalf("input%d %#x", size, got)
		}
		if got := c.Command(Query, request(Query), make([]byte, size)); got != 0x51 {
			t.Fatalf("output%d %#x", size, got)
		}
	}
	for _, op := range []uint16{Create, Query, Destroy} {
		command(t, New(nil), op, 2)
	}
}
