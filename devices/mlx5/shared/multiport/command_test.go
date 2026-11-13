// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package multiport

import (
	"encoding/binary"
	"testing"
)

type forwarding struct {
	enabled                     bool
	enableStatus, disableStatus byte
	calls                       int
}

func (b *forwarding) Enable() byte {
	b.calls++
	if b.enableStatus == 0 {
		b.enabled = true
	}
	return b.enableStatus
}
func (b *forwarding) Disable() byte {
	b.calls++
	if b.disableStatus == 0 {
		b.enabled = false
	}
	return b.disableStatus
}
func request(op uint16) []byte {
	in := make([]byte, 16)
	binary.BigEndian.PutUint16(in, op)
	if op == Create {
		in[8], in[10] = 0x80, 2
	}
	return in
}

func TestActivationRequiresForwarding(t *testing.T) {
	var s State
	out := make([]byte, 16)
	if status := s.Command(request(Create), out, nil); status != 2 || s.Active() {
		t.Fatal("activated without a backend", status)
	}
	b := &forwarding{enableStatus: 8}
	if status := s.Command(request(Create), out, b); status != 8 || s.Active() || b.enabled {
		t.Fatal("failed backend activation was committed", status)
	}
	b.enableStatus = 0
	if status := s.Command(request(Create), out, b); status != 0 || !s.Active() || !b.enabled {
		t.Fatal("activation failed", status)
	}
	calls := b.calls
	if status := s.Command(request(Create), out, b); status != 9 || b.calls != calls {
		t.Fatal("duplicate activation touched backend", status)
	}
	if status := s.Command(request(Query), out, b); status != 0 || out[8] != 0x80 || out[10] != 2 {
		t.Fatalf("wrong active context: status=%d context=%x", status, out[8:])
	}
	b.disableStatus = 6
	if status := s.Command(request(Destroy), out, b); status != 6 || !s.Active() || !b.enabled {
		t.Fatal("failed teardown discarded live state", status)
	}
	b.disableStatus = 0
	if status := s.Command(request(Destroy), out, b); status != 0 || s.Active() || b.enabled {
		t.Fatal("teardown failed", status)
	}
	if status := s.Command(request(Query), out, b); status != 0 || !zero(out[8:16]) {
		t.Fatal("query retained stale active context", status)
	}
}

func TestMalformedCommandsCannotActivate(t *testing.T) {
	// Mutate every wire bit, including UID, opmod, mode and reserved fields.
	for i := 2; i < 16; i++ {
		for bit := byte(1); bit != 0; bit <<= 1 {
			in := request(Create)
			in[i] ^= bit
			var s State
			b := &forwarding{}
			if status := s.Command(in, make([]byte, 16), b); status == 0 || s.Active() || b.calls != 0 {
				t.Fatalf("invalid byte %d bit %#x reached backend", i, bit)
			}
		}
	}
	for size := 0; size < 16; size++ {
		var s State
		b := &forwarding{}
		if s.Command(request(Create)[:size], make([]byte, 16), b) != 3 || b.calls != 0 {
			t.Fatalf("accepted truncated input %d", size)
		}
		if s.Command(request(Create), make([]byte, size), b) != 3 || b.calls != 0 {
			t.Fatalf("accepted truncated output %d", size)
		}
	}
}

func TestResetPreservesStateUntilForwardingStops(t *testing.T) {
	var s State
	b := &forwarding{}
	if s.Command(request(Create), make([]byte, 16), b) != 0 {
		t.Fatal("create failed")
	}
	b.disableStatus = 6
	if s.Reset(b) != 6 || !s.Active() || !b.enabled {
		t.Fatal("busy forwarding lost its command state")
	}
	b.disableStatus = 0
	if s.Reset(b) != 0 || s.Active() || b.enabled {
		t.Fatal("reset did not stop forwarding")
	}
	calls := b.calls
	if s.Reset(b) != 0 || b.calls != calls {
		t.Fatal("repeated reset touched an inactive backend")
	}
}
