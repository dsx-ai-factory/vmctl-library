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

func TestTxWindowControlsNewPacketsAfterLoss(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		m, mem, link := packetFixture(t)
		m.embedded, m.eswitchManager, m.enabled = true, true, true
		b := make([]byte, 128)
		b[3] = 2
		if enabled {
			b[7] = 2
		}
		if st := m.AccessManagementRegister(0x402c, true, b); st != 0 {
			t.Fatal(st)
		}
		a := &rdmaSend{psn: rc.Mask - 7, frames: make([][]byte, 32), blocks: 1}
		for i := range a.frames {
			a.frames[i] = []byte{byte(i)}
		}
		q := &rdmaQP{state: 3, send: a, issued: 1}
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
		ack := func(offset int, source [6]byte) {
			t.Helper()
			b, err := roce.Encode(roce.Packet{Opcode: roce.Ack, QPN: 23, PSN: (a.psn + uint32(offset)) & rc.Mask, SourceMAC: source, DestinationMAC: m.port.mac, Syndrome: 0x1f})
			if err != nil {
				t.Fatal(err)
			}
			if err = m.receiveRDMAAt(b, now.Add(101*time.Millisecond)); err != nil {
				t.Fatal(err)
			}
		}
		pump(0)
		if a.sent != 16 {
			t.Fatal("initial", a.sent)
		}
		pump(100 * time.Millisecond)
		if len(link.tx) != 32 || a.sent != 16 {
			t.Fatal("must retransmit all outstanding, not unsent")
		}
		want := 16
		if enabled {
			want = 8
		}
		if q.txWindow.Limit() != want {
			t.Fatal("loss bound", q.txWindow.Limit(), want)
		}
		before := q.txWindow
		ack(16, peer)
		ack(7, [6]byte{6, 5, 4, 3, 2, 1})
		if q.txWindow != before || a.index != 0 {
			t.Fatal("invalid ACK grew window")
		}
		ack(7, peer)
		before = q.txWindow
		ack(7, peer)
		if q.txWindow != before {
			t.Fatal("duplicate grew window")
		}
		pump(102 * time.Millisecond)
		want = 24
		if enabled {
			want = 17
		}
		if a.sent != want {
			t.Fatal("ACK clock ignored", a.sent, want)
		}
		if enabled {
			// Disable through the same register: immediately return to the safety ceiling.
			clear(b)
			b[3] = 2
			if st := m.AccessManagementRegister(0x402c, true, b); st != 0 {
				t.Fatal(st)
			}
			pump(103 * time.Millisecond)
			if a.sent != 24 || q.txWindow.Limit() != 16 {
				t.Fatal("disable left reduced allowance")
			}
		}
	}
}

func TestTxWindowVFInheritsPFPolicy(t *testing.T) {
	pf, _ := newTestModel(t)
	vf, _ := newTestModel(t)
	vf.parent = pf
	pf.SetRemoteTxWindow(true)
	if !vf.TxWindow() {
		t.Fatal("inherit")
	}
	pf.SetRemoteTxWindow(false)
	if vf.TxWindow() {
		t.Fatal("revoke")
	}
}
