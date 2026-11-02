// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: Apache-2.0
package model

import (
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/nvidia-dev/vmctl/shared/mlx5/roce"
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
