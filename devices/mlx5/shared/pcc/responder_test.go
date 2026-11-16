// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package pcc

import (
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/roce"
	"testing"
	"time"
)

func TestResponderBoundsDeduplicationAndExpiry(t *testing.T) {
	r, err := NewResponder(1, time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	path := roce.Packet{SourceMAC: [6]byte{2, 0, 0, 0, 0, 1}, DestinationMAC: [6]byte{2, 0, 0, 0, 0, 2}, SourceIP: [4]byte{192, 0, 2, 1}, DestinationIP: [4]byte{192, 0, 2, 2}}
	p, err := Request(path, dpa.PCCProbeID{Owner: 1, Process: 2, Sequence: 3})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(100, 0)
	if err := r.Enqueue(p, now, 123); err != nil {
		t.Fatal(err)
	}
	if err := r.Enqueue(p, now.Add(time.Microsecond), 999); err != nil || r.Pending() != 1 {
		t.Fatal("duplicate consumed capacity", err)
	}
	second, err := Request(path, dpa.PCCProbeID{Owner: 1, Process: 2, Sequence: 4})
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Enqueue(second, now, 123); err != dpa.ErrLimit {
		t.Fatal("unbounded queue", err)
	}
	clear(p.Payload) // Ownership must not depend on the receive buffer.
	if _, err := r.Transmit(now.Add(-time.Nanosecond), 0, func([]byte) bool { t.Fatal("clock regression emitted packet"); return true }); err != dpa.ErrRange {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		n, err := r.Transmit(now.Add(time.Duration(i+1)*time.Microsecond), uint32(1000+i), func(frame []byte) bool {
			packet, err := roce.Decode(frame)
			if err != nil {
				t.Fatal(err)
			}
			original, err := Request(path, dpa.PCCProbeID{Owner: 1, Process: 2, Sequence: 3})
			if err != nil {
				t.Fatal(err)
			}
			rx, tx, err := Match(original, packet)
			if err != nil || rx != 123 || tx != uint32(1000+i) {
				t.Fatal("wrong timestamps", rx, tx, err)
			}
			return i == 2
		})
		if err != nil || (i < 2 && n != 0) || (i == 2 && n != 1) {
			t.Fatal(n, err)
		}
	}
	if r.Pending() != 0 {
		t.Fatal("accepted reply retained")
	}
	for i := 0; i < 100; i++ {
		if err := r.Enqueue(second, now, 123); err != nil {
			t.Fatal(err)
		}
		if n, err := r.Transmit(now.Add(time.Millisecond), 0, func([]byte) bool { t.Fatal("expired reply transmitted"); return true }); err != nil || n != 0 || r.Pending() != 0 {
			t.Fatal("expiry leaked queue", n, err)
		}
	}
}
