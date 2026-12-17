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

func TestRDMAWriteProtectionAndDuplicate(t *testing.T) {
	for _, scenario := range []string{"valid", "wrong key", "wrong PD", "remote write disabled", "out of bounds", "QP write disabled", "corrupt packet"} {
		t.Run(scenario, func(t *testing.T) {
			m, mem, link := packetFixture(t)
			key := m.mkeys[1]
			set(key, "mkc", "rw", 1)
			set(key, "mkc", "length64", 0)
			set(key, "mkc", "start_addr", 0x60000)
			set(key, "mkc", "len", 32)
			q := &rdmaQP{state: 3}
			qpSet(q.context[:], 0x28, 24, 1)
			qpSet(q.context[:], 0x491, 1, 1)
			qpSet(q.context[:], 0xa8, 24, 17)
			m.rdmaQPs[23] = q
			p := roce.Packet{DestinationMAC: m.port.mac, Opcode: roce.WriteOnly, QPN: 23, Key: 0x144, Address: 0x60000, Length: 4, Payload: []byte{1, 2, 3, 4}}
			switch scenario {
			case "wrong key":
				p.Key++
			case "wrong PD":
				qpSet(q.context[:], 0x28, 24, 2)
			case "remote write disabled":
				set(key, "mkc", "rw", 0)
			case "out of bounds":
				p.Address += 31
			case "QP write disabled":
				qpSet(q.context[:], 0x491, 1, 0)
			}
			wire, err := roce.Encode(p)
			if err != nil {
				t.Fatal(err)
			}
			if scenario == "corrupt packet" {
				wire[len(wire)-1] ^= 1
			}
			if err = m.receiveRDMA(wire); err != nil {
				t.Fatal(err)
			}
			if scenario == "valid" {
				if !bytes.Equal(mem.data[0x60000:0x60004], p.Payload) {
					t.Fatal("write did not reach memory")
				}
				clear(mem.data[0x60000:0x60004])
				if err = m.receiveRDMA(wire); err != nil {
					t.Fatal(err)
				}
				if !allZero(mem.data[0x60000:0x60020]) {
					t.Fatal("duplicate replayed DMA")
				}
				if len(link.tx) != 2 {
					t.Fatal("duplicate was not re-ACKed")
				}
			} else {
				if !allZero(mem.data[0x60000:0x60040]) {
					t.Fatal("invalid request changed memory")
				}
				if scenario == "corrupt packet" {
					if len(link.tx) != 0 {
						t.Fatal("ACKed corrupt frame")
					}
					return
				}
				if len(link.tx) != 1 {
					t.Fatal("missing NAK")
				}
				ack, err := roce.Decode(link.tx[0])
				if err != nil || ack.Syndrome != 0x62 {
					t.Fatalf("NAK: %+v %v", ack, err)
				}
			}
		})
	}
}

func TestRDMAWriteSegmentsAndReset(t *testing.T) {
	m, mem, _ := packetFixture(t)
	set(m.mkeys[1], "mkc", "rw", 1)
	q := &rdmaQP{state: 3}
	qpSet(q.context[:], 0x28, 24, 1)
	qpSet(q.context[:], 0x491, 1, 1)
	m.rdmaQPs[23] = q
	for i, opcode := range []byte{roce.WriteFirst, roce.WriteMiddle, roce.WriteLast} {
		p := roce.Packet{DestinationMAC: m.port.mac, Opcode: opcode, QPN: 23, PSN: uint32(i), Key: 0x144, Address: 0x60000, Length: 9, Payload: []byte{byte(i + 1), byte(i + 1), byte(i + 1)}}
		wire, err := roce.Encode(p)
		if err != nil {
			t.Fatal(err)
		}
		if err = m.receiveRDMA(wire); err != nil {
			t.Fatal(err)
		}
	}
	if !bytes.Equal(mem.data[0x60000:0x60009], []byte{1, 1, 1, 2, 2, 2, 3, 3, 3}) || q.receive.active || q.msn != 1 {
		t.Fatal("segmented write state or data")
	}
	q.send = &rdmaSend{}
	q.receive.active = true
	in, out := make([]byte, 16), make([]byte, 16)
	binary.BigEndian.PutUint32(in[8:], 23)
	if err := m.rdmaQPCommand(0x50a, in, out); err != nil || out[0] != 0 {
		t.Fatalf("reset: %x %v", out, err)
	}
	if q.send != nil || q.receive.active || q.state != 0 || q.msn != 0 {
		t.Fatal("reset retained transfer state")
	}
}

func TestRDMAReorderAcrossWritesAndWrap(t *testing.T) {
	m, mem, link := packetFixture(t)
	set(m.mkeys[1], "mkc", "rw", 1)
	q := &rdmaQP{state: 3}
	q.window.Reset(0xfffffe)
	qpSet(q.context[:], 0x28, 24, 1)
	qpSet(q.context[:], 0x491, 1, 1)
	m.rdmaQPs[23] = q
	frames := make([][]byte, 4)
	for i, op := range []byte{roce.WriteFirst, roce.WriteLast, roce.WriteOnly, roce.WriteOnly} {
		p := roce.Packet{DestinationMAC: m.port.mac, Opcode: op, QPN: 23, PSN: uint32(0xfffffe+i) & 0xffffff, Key: 0x144, Address: 0x60000, Length: 3, Payload: []byte{byte(i + 1), byte(i + 1), byte(i + 1)}}
		if i == 0 {
			p.Length = 6
		}
		var err error
		frames[i], err = roce.Encode(p)
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, i := range []int{2, 1, 2, 0, 3, 0, 1, 2} {
		if err := m.receiveRDMA(frames[i]); err != nil {
			t.Fatal(err)
		}
	}
	if !bytes.Equal(mem.data[0x60000:0x60006], []byte{4, 4, 4, 2, 2, 2}) || q.msn != 3 || q.window.Len() != 0 {
		t.Fatal("reordering or duplicate corrupted overlapping writes")
	}
	for i, frame := range link.tx {
		p, err := roce.Decode(frame)
		if err != nil {
			t.Fatal(err)
		}
		if i < 3 && p.PSN != 0xfffffd {
			t.Fatal("ACK crossed receive hole", p.PSN)
		}
	}
}
func TestRDMAInvalidationBeforeBufferedDMA(t *testing.T) {
	m, mem, _ := packetFixture(t)
	set(m.mkeys[1], "mkc", "rw", 1)
	q := &rdmaQP{state: 3}
	qpSet(q.context[:], 0x28, 24, 1)
	qpSet(q.context[:], 0x491, 1, 1)
	m.rdmaQPs[23] = q
	p := roce.Packet{DestinationMAC: m.port.mac, Opcode: roce.WriteOnly, QPN: 23, PSN: 1, Key: 0x144, Address: 0x60000, Length: 3, Payload: []byte{1, 2, 3}}
	wire, _ := roce.Encode(p)
	if err := m.receiveRDMA(wire); err != nil {
		t.Fatal(err)
	}
	set(m.mkeys[1], "mkc", "rw", 0)
	p.PSN = 0
	wire, _ = roce.Encode(p)
	if err := m.receiveRDMA(wire); err != nil {
		t.Fatal(err)
	}
	if q.state != 6 || q.window.Len() != 0 || !allZero(mem.data[0x60000:0x60006]) {
		t.Fatal("revoked registration allowed queued DMA")
	}
}
func TestRDMACumulativeAckRejectsUnsentAndStale(t *testing.T) {
	m, _, _ := packetFixture(t)
	a := &rdmaSend{psn: 0xfffffe, frames: make([][]byte, 2), sent: 2}
	b := &rdmaSend{psn: 0, frames: make([][]byte, 2), sent: 1}
	a.next = b
	q := &rdmaQP{state: 3, send: a}
	m.rdmaQPs[23] = q
	ack := func(psn uint32) {
		t.Helper()
		p := roce.Packet{DestinationMAC: m.port.mac, Opcode: roce.Ack, QPN: 23, PSN: psn, Syndrome: 0x1f}
		wire, _ := roce.Encode(p)
		if err := m.receiveRDMA(wire); err != nil {
			t.Fatal(err)
		}
	}
	ack(1)
	if a.acknowledged || b.index != 0 {
		t.Fatal("unsent ACK completed data")
	}
	ack(0)
	if !a.acknowledged || b.index != 1 || b.acknowledged {
		t.Fatal("cumulative ACK failed")
	}
	ack(0xffffff)
	if b.index != 1 {
		t.Fatal("stale ACK regressed state")
	}
	b.sent = 2
	p := roce.Packet{DestinationMAC: m.port.mac, Opcode: roce.Ack, QPN: 23, PSN: 1, Syndrome: 0x62}
	wire, _ := roce.Encode(p)
	if err := m.receiveRDMA(wire); err != nil {
		t.Fatal(err)
	}
	if a.failure != 0 || b.failure != 0x13 {
		t.Fatal("NAK corrupted an earlier acknowledged WQE")
	}
}

func TestRDMAPipelineLossRetryAndCQBackpressure(t *testing.T) {
	sender, sm, sl := packetFixture(t)
	receiver, rm, rl := packetFixture(t)
	set(receiver.mkeys[1], "mkc", "rw", 1)
	q := &rdmaQP{state: 3, ring: dmaRing{Pages: []uint64{0x70000}, PageShift: 12, LogSize: 3, LogStride: 6}}
	qpSet(q.context[:], 0x28, 24, 1)
	qpSet(q.context[:], 0x40, 3, 4)
	qpSet(q.context[:], 0xa8, 24, 24)
	qpSet(q.context[:], 0x3e8, 24, 1)
	qpSet(q.context[:], 0x500, 64, 0x30080)
	qpSet(q.context[:], 0x3c8, 24, 0xfffffe)
	copy(q.context[62:68], receiver.port.mac[:])
	sender.rdmaQPs[23] = q
	rq := &rdmaQP{state: 3}
	qpSet(rq.context[:], 0x28, 24, 1)
	qpSet(rq.context[:], 0x491, 1, 1)
	qpSet(rq.context[:], 0xa8, 24, 23)
	rq.window.Reset(0xfffffe)
	receiver.rdmaQPs[24] = rq
	for i := 0; i < 6; i++ {
		w := sm.data[0x70000+i*64 : 0x70000+i*64+48]
		w[3] = 8
		binary.BigEndian.PutUint16(w[1:], uint16(i))
		binary.BigEndian.PutUint32(w[4:], 23<<8|3)
		w[11] = 8
		binary.BigEndian.PutUint64(w[16:], uint64(0x60000+i*4))
		binary.BigEndian.PutUint32(w[24:], 0x144)
		binary.BigEndian.PutUint32(w[32:], 4)
		binary.BigEndian.PutUint32(w[36:], 0x144)
		binary.BigEndian.PutUint64(w[40:], uint64(0x80000+i*4))
		copy(sm.data[0x80000+i*4:], []byte{byte(i + 1), 2, 3, 4})
	}
	binary.BigEndian.PutUint32(sm.data[0x30084:], 6)
	if err := sender.pumpRDMA(); err != nil {
		t.Fatal(err)
	}
	if len(sl.tx) != 6 {
		t.Fatal("WQEs did not pipeline", len(sl.tx))
	}
	for _, i := range []int{5, 3, 4, 2, 1, 1} {
		if err := receiver.receiveRDMA(sl.tx[i]); err != nil {
			t.Fatal(err)
		}
	}
	for _, ack := range rl.tx {
		if err := sender.receiveRDMA(ack); err != nil {
			t.Fatal(err)
		}
	}
	if q.send.index != 0 || !allZero(rm.data[0x60000:0x60018]) {
		t.Fatal("hole allowed ACK or DMA progress")
	}
	q.last = time.Now().Add(-time.Second)
	if err := sender.pumpRDMA(); err != nil {
		t.Fatal(err)
	}
	if len(sl.tx) != 12 {
		t.Fatal("missing retransmit", len(sl.tx))
	}
	if err := receiver.receiveRDMA(sl.tx[6]); err != nil {
		t.Fatal(err)
	}
	if err := sender.receiveRDMA(rl.tx[len(rl.tx)-1]); err != nil {
		t.Fatal(err)
	}
	if err := sender.pumpRDMA(); err != nil {
		t.Fatal(err)
	}
	if sender.cqs[1].producer != 4 || q.send == nil || !q.send.acknowledged {
		t.Fatal("CQ capacity did not stop retirement")
	}
	q.last = time.Now().Add(-time.Second)
	q.retries = 7
	if err := sender.pumpRDMA(); err != nil {
		t.Fatal(err)
	}
	if q.send.failure != 0 || q.state != 3 {
		t.Fatal("CQ pressure produced network timeout")
	}
	for i := 0; i < 4; i++ {
		if got := binary.BigEndian.Uint16(sm.data[0x40000+i*64+60:]); got != uint16(i) {
			t.Fatal("completion order", got)
		}
	}
	binary.BigEndian.PutUint32(sm.data[0x30000:], 4)
	if err := sender.pumpRDMA(); err != nil {
		t.Fatal(err)
	}
	if q.send != nil || sender.cqs[1].producer != 6 || !bytes.Equal(rm.data[0x60000:0x60018], sm.data[0x80000:0x80018]) {
		t.Fatal("completion/data after retry")
	}
}

func TestRDMARetryExhaustionAndFlush(t *testing.T) {
	m, mem, _ := packetFixture(t)
	a := &rdmaSend{frames: [][]byte{{1}}, sent: 1, blocks: 1}
	a.control[11] = 8
	b := &rdmaSend{frames: [][]byte{{2}}, blocks: 1, counter: 1}
	b.control[11] = 8
	a.next = b
	q := &rdmaQP{state: 3, send: a, issued: 2, retries: 7, last: time.Now().Add(-time.Second)}
	qpSet(q.context[:], 0x500, 64, 0x30080)
	qpSet(q.context[:], 0x3e8, 24, 1)
	m.rdmaQPs[23] = q
	binary.BigEndian.PutUint32(mem.data[0x30084:], 2)
	if err := m.pumpRDMA(); err != nil {
		t.Fatal(err)
	}
	if err := m.pumpRDMA(); err != nil {
		t.Fatal(err)
	}
	if q.state != 6 || q.send != nil || mem.data[0x40000+55] != 0x15 || mem.data[0x40040+55] != 5 {
		t.Fatal("expected retry error followed by flush")
	}
}

func TestRDMAConnectionIDsNotReusedAfterDestroyOrReset(t *testing.T) {
	m, _, _ := packetFixture(t)
	create := func() uint32 {
		t.Helper()
		in := make([]byte, 280)
		qpSet(in[24:256], 0x565, 3, 1)
		binary.BigEndian.PutUint64(in[272:], 0x70000)
		return mustCommand(t, m, 0x500, in)
	}
	first := create()
	request := make([]byte, 272)
	binary.BigEndian.PutUint32(request[8:], first)
	mustCommand(t, m, 0x501, request[:16])
	second := create()
	if first == second {
		t.Fatal("destroy reused wire identity")
	}
	binary.BigEndian.PutUint32(request[8:], second)
	m.rdmaQPs[second].state = 3
	mustCommand(t, m, 0x50a, request[:16])
	if out := firmware(t, m, 0x502, request, 16); out[0] != 4 {
		t.Fatal("retired connection reactivated")
	}
	m.Reset()
	m.initialized = true
	third := create()
	if third <= second {
		t.Fatal("controller reset reused wire identity")
	}
}

func TestUDDoesNotEnterRCQP(t *testing.T) {
	m, mem, link := packetFixture(t)
	q := &rdmaQP{state: 3}
	m.rdmaQPs[1] = q
	before := append([]byte(nil), mem.data...)
	frame, err := roce.Encode(roce.Packet{Opcode: roce.UDSendOnly, QPN: 1, SourceQPN: 1, QKey: 0x80010000, DestinationMAC: m.port.mac, AckRequest: true, Payload: []byte{1, 2, 3, 4}})
	if err != nil {
		t.Fatal(err)
	}
	if err := m.receiveRDMA(frame); err != nil {
		t.Fatal(err)
	}
	if len(link.tx) != 0 || q.msn != 0 || !bytes.Equal(before, mem.data) {
		t.Fatal("UD management packet changed RC state or emitted ACK")
	}
}
