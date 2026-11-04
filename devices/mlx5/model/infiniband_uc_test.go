// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"testing"

	"github.com/nvidia-dev/vmctl/devices/mlx5/ib/transport"
)

func ibUCPair(t *testing.T) (*Model, *memory, *Model, *memory, uint32, uint32) {
	t.Helper()
	a, am := ibFirmwareFixture(t, 0x100)
	b, bm := ibFirmwareFixture(t, 0x200)
	al, bl := &ibTestCable{up: true}, &ibTestCable{up: true}
	al.peer, bl.peer = bl, al
	a.SetInfiniBandLink(al)
	b.SetInfiniBandLink(bl)
	for i, m := range []*Model{a, b} {
		if err := m.HandleEvents(); err != nil {
			t.Fatal(err)
		}
		ibActivate(t, m, uint16(i+1))
	}
	aq, bq := ibCreateQP(t, a, 1, false), ibCreateQP(t, b, 1, false)
	for i, m := range []*Model{a, b} {
		qpn, remote := aq, bq
		if i == 1 {
			qpn, remote = bq, aq
		}
		ibModify(t, m, qpn, 0x502, func(c []byte) {
			c[61] = 1
			c[146] = 0x40 // Remote write only: UC cannot enable remote read/atomic.
		})
		// UC INIT->RTR carries the connected path, MTU, remote QPN and PSN,
		// without RC read/atomic depths or RNR/retry settings.
		ibModify(t, m, qpn, 0x503, func(c []byte) {
			c[8] = 5 << 5
			c[61] = 1
			binary.BigEndian.PutUint32(c[20:], remote)
			binary.BigEndian.PutUint16(c[30:], uint16(2-i))
		})
		ibModify(t, m, qpn, 0x504, func([]byte) {})
	}
	return a, am, b, bm, aq, bq
}

func TestInfiniBandGuestUCOperations(t *testing.T) {
	for _, op := range []byte{0x0a, 0x08} {
		t.Run(fmt.Sprintf("opcode-%02x", op), func(t *testing.T) {
			a, am, b, bm, aq, bq := ibUCPair(t)
			// Exercise the firmware CREATE/MODIFY/QUERY path, then guest SQ/RQ
			// decoding, peer framing, segmented transport, DMA and both CQ paths.
			query := make([]byte, 16)
			binary.BigEndian.PutUint32(query[8:], aq)
			out := firmware(t, a, 0x50b, query, 272)
			if out[0] != 0 || out[25] != 1 || out[24]>>4 != 3 || a.ib.qps[aq].config.Type != transport.UC || a.ib.qps[aq].config.DestinationLID != 2 || a.ib.qps[aq].config.DestinationQPN != bq {
				t.Fatalf("UC firmware path/query mismatch: %x %+v", out, a.ib.qps[aq].config)
			}
			payload := bytes.Repeat([]byte{0x5d}, 8193)
			copy(am.data[0x60000:], payload)
			if op == 0x0a {
				ibSGE(bm.data[0x50000:], 0x70000, uint32(len(payload)))
				binary.BigEndian.PutUint32(bm.data[0x30010:], 1)
			}
			w := am.data[0x50080:0x500c0]
			w[3], w[11] = op, 8
			offset, ds := 16, uint32(2)
			if op == 0x08 {
				offset, ds = 32, 3
				binary.BigEndian.PutUint64(w[16:], 0x70000)
				binary.BigEndian.PutUint32(w[24:], 0x144)
			}
			binary.BigEndian.PutUint32(w[4:], aq<<8|ds)
			ibSGE(w[offset:], 0x60000, uint32(len(payload)))
			binary.BigEndian.PutUint32(am.data[0x30014:], 1)
			a.ringSQ(2, aq)
			ibPump(t, a, b)
			if a.cqs[1].producer != 1 || am.data[0x4003f] != 0 || !bytes.Equal(bm.data[0x70000:0x70000+len(payload)], payload) {
				t.Fatalf("UC data/completion mismatch: %x", am.data[0x40000:0x40040])
			}
			if op == 0x0a {
				if b.cqs[2].producer != 1 || bm.data[0x4103f] != 0x20 || binary.BigEndian.Uint32(bm.data[0x4102c:]) != uint32(len(payload)) {
					t.Fatal("UC SEND receive completion mismatch")
				}
			} else if b.cqs[2].producer != 0 {
				t.Fatal("UC WRITE consumed a receive request")
			}
			sender, _ := a.ib.engine.QP(aq)
			receiver, _ := b.ib.engine.QP(bq)
			if sender.SendPSN != 3 || receiver.ReceivePSN != 3 || sender.State != transport.RTS || receiver.State != transport.RTS {
				t.Fatalf("UC PSN/state mismatch: sender=%+v receiver=%+v", sender, receiver)
			}
		})
	}
}
