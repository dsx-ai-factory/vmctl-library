// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package pcc

import (
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/roce"
	"testing"
	"time"
)

func TestTransportOwnershipAndRetirement(t *testing.T) {
	tracker, err := dpa.NewPCCProbes(1, 2, 1, time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	transport := NewTransport(tracker)
	now := time.Unix(100, 0)
	path := roce.Packet{SourceMAC: [6]byte{2, 0, 0, 0, 0, 1}, DestinationMAC: [6]byte{2, 0, 0, 0, 0, 2}, SourceIP: [4]byte{192, 0, 2, 1}, DestinationIP: [4]byte{192, 0, 2, 2}}
	if _, err := transport.Queue(1, roce.Packet{}, now); err == nil || tracker.Pending() != 0 {
		t.Fatal("invalid path consumed capacity", err)
	}
	id, err := transport.Queue(1, path, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := transport.Queue(2, path, now); err != dpa.ErrLimit {
		t.Fatal("unbounded requests", err)
	}
	var request roce.Packet
	if n, err := transport.Transmit(now, 100, func(flow uint64, frame []byte) bool {
		var err error
		request, err = roce.Decode(frame)
		if err != nil || flow != 1 {
			t.Fatal(flow, err)
		}
		request.Payload = append([]byte(nil), request.Payload...)
		clear(frame) // Consumer mutation cannot damage a subsequent retry.
		return false
	}); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	reply, err := Response(request, 500, 600, 48)
	if err != nil {
		t.Fatal(err)
	}
	if err := transport.Receive(reply, now, 200, func(dpa.PCCProbeResult) error { t.Fatal("unsent reply completed"); return nil }); err != dpa.ErrPermission {
		t.Fatal(err)
	}
	path.DestinationMAC[5]++
	if n, err := transport.Transmit(now.Add(time.Microsecond), 1000, func(flow uint64, frame []byte) bool {
		p, err := roce.Decode(frame)
		if err != nil || p.DestinationMAC == path.DestinationMAC {
			t.Fatal("snapshot mutated", err)
		}
		return true
	}); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	if err := transport.Receive(reply, now.Add(2*time.Microsecond), 2000, func(r dpa.PCCProbeResult) error {
		if r.Sent != 1000 || r.Received != 2000 {
			t.Fatal(r)
		}
		return dpa.ErrBusy
	}); err != dpa.ErrBusy {
		t.Fatal(err)
	}
	transport.Expire(now.Add(time.Second))
	if transport.Pending() != 1 {
		t.Fatal("backpressured reply lost")
	}
	if err := transport.Retry(func(dpa.PCCProbeResult) error { return nil }); err != nil || transport.Pending() != 0 || tracker.Contains(id) {
		t.Fatal("published request retained", err)
	}
	for i := 0; i < 100; i++ {
		if _, err := transport.Queue(1, path, now); err != nil {
			t.Fatal(err)
		}
		transport.Expire(now.Add(time.Millisecond))
		if transport.Pending() != 0 {
			t.Fatal("expiry leaked snapshot")
		}
	}
	if _, err := transport.Queue(1, path, now); err != nil {
		t.Fatal(err)
	}
	transport.RemoveFlow(1)
	if transport.Pending() != 0 {
		t.Fatal("retired flow retained snapshot")
	}
	if _, err := transport.Queue(1, path, now); err != nil {
		t.Fatal(err)
	}
	transport.Close()
	if transport.Pending() != 0 {
		t.Fatal("closed transport retained snapshot")
	}
	if _, err := transport.Queue(1, path, now); err != dpa.ErrClosed {
		t.Fatal(err)
	}
}
