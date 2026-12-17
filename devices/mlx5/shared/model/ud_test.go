// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/binary"
	"testing"
	"time"

	"github.com/NVIDIA/vmctl/devices/mlx5/shared/roce"
)

func udFixture(t *testing.T) (*Model, *memory, *testLink, uint32) {
	t.Helper()
	m, mem, link := packetFixture(t)
	m.userContexts[1] = true
	m.resourceOwners[resourceKey{0x800, 1}] = 1
	m.resources[resourceKey{0x802, 2}] = true
	m.resourceOwners[resourceKey{0x802, 2}] = 1
	m.cqs[1].owner = 1
	m.cqs[2].owner = 1
	gid := &m.roceAddresses[0]
	gid[27] = 2
	gid[10] = 255
	gid[11] = 255
	copy(gid[12:], []byte{1, 1, 1, 7})
	in := steeringRequest(1, 280)
	c := in[24:256]
	for _, f := range []struct {
		o, w int
		v    uint64
	}{{8, 8, 2}, {0x28, 24, 1}, {0x49, 4, 2}, {0x51, 4, 2}, {0x68, 24, 2}, {0x3e8, 24, 1}, {0x4e8, 24, 2}, {0x500, 64, 0x30080}} {
		qpSet(c, f.o, f.w, f.v)
	}
	binary.BigEndian.PutUint64(in[272:], 0x70000)
	id := mustCommand(t, m, 0x500, in)
	for i, op := range []uint16{0x502, 0x503, 0x504} {
		in = steeringRequest(1, 272)
		binary.BigEndian.PutUint32(in[8:], id)
		qpSet(in[24:256], 0x540, 32, 0x11111111)
		mustCommand(t, m, op, in)
		if m.rdmaQPs[id].state != byte(i+1) {
			t.Fatal("transition state")
		}
	}
	return m, mem, link, id
}

func postUDSend(m *Model, mem *memory, id uint32, inline bool) []byte {
	payload := []byte{9, 8, 7, 6, 5}
	q := m.rdmaQPs[id]
	w := mem.data[0x70040:0x700a0]
	w[3] = 0xa
	binary.BigEndian.PutUint32(w[4:], id<<8|5)
	w[11] = 8
	av := w[16:64]
	binary.BigEndian.PutUint32(av, 0x11111111)
	binary.BigEndian.PutUint32(av[8:], 0x80000000|id)
	copy(av[20:26], m.port.mac[:])
	av[27] = 64
	copy(av[32:48], m.roceAddresses[0][:])
	if inline {
		binary.BigEndian.PutUint32(w[64:], 0x80000000|uint32(len(payload)))
		copy(w[68:], payload)
	} else {
		copy(mem.data[0x80000:], payload)
		binary.BigEndian.PutUint32(w[64:], uint32(len(payload)))
		binary.BigEndian.PutUint32(w[68:], 0x144)
		binary.BigEndian.PutUint64(w[72:], 0x80000)
	}
	binary.BigEndian.PutUint32(mem.data[0x30084:], 2)
	if q.ud == nil {
		panic("missing UD")
	}
	return payload
}

func postUDReceive(mem *memory, n uint32, capacity uint32, key uint32) {
	w := mem.data[0x70000+16*(n&3):]
	binary.BigEndian.PutUint32(w, capacity)
	binary.BigEndian.PutUint32(w[4:], key)
	binary.BigEndian.PutUint64(w[8:], 0x60000)
	binary.BigEndian.PutUint32(mem.data[0x30080:], n+1)
}

func TestUDPrivateQueueRoundTrip(t *testing.T) {
	for _, inline := range []bool{false, true} {
		t.Run(map[bool]string{false: "registered", true: "inline"}[inline], func(t *testing.T) {
			m, mem, link, id := udFixture(t)
			payload := postUDSend(m, mem, id, inline)
			postUDReceive(mem, 0, 100, 0x144)
			if err := m.pumpRDMAAt(time.Now()); err != nil {
				t.Fatal(err)
			}
			if len(link.tx) != 1 || m.cqs[1].producer != 1 || m.rdmaQPs[id].consumer != 2 {
				t.Fatal("send was not completed exactly once")
			}
			p, err := roce.Decode(link.tx[0])
			if err != nil || !bytes.Equal(p.Payload, payload) || p.Opcode != roce.UDSendOnly || p.QPN != id || p.SourceQPN != id || p.QKey != 0x11111111 {
				t.Fatalf("wire: %+v %v", p, err)
			}
			if err = m.receiveRDMA(link.tx[0]); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(mem.data[0x60028:0x60028+len(payload)], payload) || !bytes.Equal(mem.data[0x60014:0x60028], link.tx[0][14:34]) {
				t.Fatal("receive payload/GRH differs")
			}
			cqe := mem.data[0x41000:0x41040]
			if m.cqs[2].producer != 1 || binary.BigEndian.Uint32(cqe[44:]) != uint32(40+len(payload)) || binary.BigEndian.Uint32(cqe[56:]) != id || cqe[63]>>4 != 2 {
				t.Fatalf("receive CQE %x", cqe)
			}
			if len(link.tx) != 1 {
				t.Fatal("UD emitted an ACK")
			}
			// Duplicate UD packets are distinct datagrams, not RC replay requests.
			postUDReceive(mem, 1, 100, 0x144)
			if err = m.receiveRDMA(link.tx[0]); err != nil || m.cqs[2].producer != 2 {
				t.Fatal("UD duplicate handling", err)
			}
		})
	}
}

func TestUDReceiveProtectionAndDrops(t *testing.T) {
	for _, scenario := range []string{"wrong qkey", "wrong destination", "empty RQ", "bad key", "short receive", "corrupt", "CQ full"} {
		t.Run(scenario, func(t *testing.T) {
			m, mem, link, id := udFixture(t)
			postUDSend(m, mem, id, false)
			postUDReceive(mem, 0, 100, 0x144)
			if err := m.pumpRDMA(); err != nil {
				t.Fatal(err)
			}
			p, err := roce.Decode(link.tx[0])
			if err != nil {
				t.Fatal(err)
			}
			switch scenario {
			case "wrong qkey":
				p.QKey++
			case "wrong destination":
				p.DestinationIP[3]++
			case "empty RQ":
				binary.BigEndian.PutUint32(mem.data[0x30080:], 0)
			case "bad key":
				postUDReceive(mem, 0, 100, 0x145)
			case "short receive":
				postUDReceive(mem, 0, 42, 0x144)
			case "CQ full":
				m.cqs[2].producer = 4
			}
			frame, err := roce.Encode(p)
			if err != nil {
				t.Fatal(err)
			}
			if scenario == "corrupt" {
				frame[len(frame)-1] ^= 1
			}
			if err = m.receiveRDMA(frame); err != nil {
				t.Fatal(err)
			}
			if !allZero(mem.data[0x60000:0x60100]) {
				t.Fatal("invalid receive performed DMA")
			}
			if scenario == "bad key" || scenario == "short receive" {
				if m.rdmaQPs[id].state != 6 || m.cqs[2].producer != 1 || mem.data[0x4103f]>>4 != 0xe {
					t.Fatal("missing receive error completion")
				}
			} else if m.rdmaQPs[id].ud.consumer != 0 {
				t.Fatal("drop consumed a WQE")
			}
		})
	}
}

func TestUDCompletionPressureAndLifetime(t *testing.T) {
	m, mem, link, id := udFixture(t)
	postUDSend(m, mem, id, false)
	m.cqs[1].producer = 4
	if err := m.pumpRDMA(); err != nil {
		t.Fatal(err)
	}
	if len(link.tx) != 1 || m.rdmaQPs[id].send == nil {
		t.Fatal("missing blocked completion")
	}
	if err := m.pumpRDMA(); err != nil || len(link.tx) != 1 {
		t.Fatal("CQ pressure retransmitted datagram", err)
	}
	binary.BigEndian.PutUint32(mem.data[0x30000:], 4)
	if err := m.pumpRDMA(); err != nil || m.rdmaQPs[id].send != nil || len(link.tx) != 1 {
		t.Fatal("completion retry", err)
	}
	for _, r := range []struct {
		op uint16
		id uint32
	}{{0x401, 1}, {0x401, 2}, {0x801, 1}, {0x803, 2}} {
		in := steeringRequest(1, 16)
		binary.BigEndian.PutUint32(in[8:], r.id)
		ownerStatus(t, m, r.op, in, 16, 6)
	}
	in := steeringRequest(2, 16)
	binary.BigEndian.PutUint32(in[8:], id)
	ownerStatus(t, m, 0x501, in, 16, 5)
	in = steeringRequest(1, 16)
	binary.BigEndian.PutUint32(in[8:], id)
	ownerStatus(t, m, 0x50a, in, 16, 0)
	transition := steeringRequest(1, 272)
	binary.BigEndian.PutUint32(transition[8:], id)
	ownerStatus(t, m, 0x502, transition, 16, 4)
	ownerStatus(t, m, 0x501, in, 16, 0)
	if err := m.pumpRDMA(); err != nil || len(link.tx) != 1 {
		t.Fatal("destroyed QP emitted data", err)
	}
}
