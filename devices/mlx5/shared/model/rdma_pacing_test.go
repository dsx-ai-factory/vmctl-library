// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/rc"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/roce"
	"testing"
	"time"
)

func TestPCCPacingResumesRetriesAndSkipsAcknowledgedFrames(t *testing.T) {
	for _, ackDuringRetry := range []bool{false, true} {
		m, mem, link := packetFixture(t)
		a := &rdmaSend{psn: 100, frames: make([][]byte, 3), blocks: 1}
		for i := range a.frames {
			a.frames[i] = make([]byte, 1000)
			a.frames[i][0] = byte(i)
		}
		pacer, err := rc.NewPacer(8_000_000)
		if err != nil {
			t.Fatal(err)
		}
		q := &rdmaQP{state: 3, send: a, issued: 1, pacer: pacer}
		m.rdmaQPs[23] = q
		qpSet(q.context[:], 0x500, 64, 0x30080)
		binary.BigEndian.PutUint32(mem.data[0x30084:], 1)
		peer := [6]byte{1, 2, 3, 4, 5, 6}
		copy(q.context[62:68], peer[:])
		now := time.Unix(1, 0)
		pump := func(dt time.Duration) {
			t.Helper()
			if err := m.pumpRDMAAt(now.Add(dt)); err != nil {
				t.Fatal(err)
			}
		}
		pump(0)
		pump(0)
		if len(link.tx) != 1 || a.sent != 1 {
			t.Fatal("new packets bypassed pacing", len(link.tx), a.sent)
		}
		pump(time.Millisecond)
		pump(2 * time.Millisecond)
		if len(link.tx) != 3 || a.sent != 3 {
			t.Fatal("new packet progress", len(link.tx), a.sent)
		}
		pump(100 * time.Millisecond)
		if len(link.tx) != 4 || !q.retryPending || a.retryNext != 1 || q.retries != 1 {
			t.Fatal("retry did not pause", len(link.tx), a.retryNext, q.retries)
		}
		if ackDuringRetry {
			frame, err := roce.Encode(roce.Packet{Opcode: roce.Ack, QPN: 23, PSN: 101, SourceMAC: peer, DestinationMAC: m.port.mac, Syndrome: 0x1f})
			if err != nil {
				t.Fatal(err)
			}
			if err := m.receiveRDMAAt(frame, now.Add(100*time.Millisecond)); err != nil {
				t.Fatal(err)
			}
			if a.index != 2 {
				t.Fatal("ACK not applied", a.index)
			}
		}
		pump(101 * time.Millisecond)
		if ackDuringRetry {
			if len(link.tx) != 5 || link.tx[4][0] != 2 || q.retryPending {
				t.Fatal("retry ignored ACK", len(link.tx), q.retryPending)
			}
		} else {
			if len(link.tx) != 5 || link.tx[4][0] != 1 || !q.retryPending {
				t.Fatal("retry restarted instead of resuming")
			}
			pump(102 * time.Millisecond)
			if len(link.tx) != 6 || link.tx[5][0] != 2 || q.retryPending || q.retries != 1 {
				t.Fatal("retry failed to drain")
			}
		}
	}
}
