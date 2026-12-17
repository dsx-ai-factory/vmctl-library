// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/roce"
	"testing"
)

func TestRoCEVersionsCapability(t *testing.T) {
	m, _, _ := packetFixture(t)
	in := make([]byte, 16)
	binary.BigEndian.PutUint16(in[6:], 9) // current RoCE capability group
	out := firmware(t, m, 0x100, in, 4112)
	if out[0] != 0 || out[35] != 5 {
		t.Fatalf("RoCE version mask/status: %x/%x", out[35], out[0])
	}
}

func TestUDVersion1GIDWire(t *testing.T) {
	m, mem, link, id := udFixture(t)
	m.roceAddresses[0][27] = 0
	postUDSend(m, mem, id, false)
	if err := m.pumpRDMA(); err != nil {
		t.Fatal(err)
	}
	if len(link.tx) != 1 || binary.BigEndian.Uint16(link.tx[0][12:]) != 0x8915 {
		t.Fatal("RoCEv1 GID did not select Ethernet/GRH wire framing")
	}
}

func TestUDVersion1ReceiveAndGIDIsolation(t *testing.T) {
	for _, kind := range []string{"mapped", "linklocal"} {
		for _, bad := range []string{"", "wrong GID", "wrong version", "corrupt"} {
			t.Run(kind+"/"+bad, func(t *testing.T) {
				m, mem, link, id := udFixture(t)
				g := &m.roceAddresses[0]
				g[27] = 0
				if kind == "linklocal" {
					clear(g[:16])
					g[0] = 0xfe
					g[1] = 0x80
					g[15] = 7
				}
				payload := postUDSend(m, mem, id, false)
				postUDReceive(mem, 0, 100, 0x144)
				if err := m.pumpRDMA(); err != nil {
					t.Fatal(err)
				}
				wire := link.tx[0]
				switch bad {
				case "wrong GID":
					g[0] ^= 1 // Same low32 bits must not match another GID.
				case "wrong version":
					g[27] = 2
				case "corrupt":
					wire[len(wire)-1] ^= 1
				}
				if err := m.receiveRDMA(wire); err != nil {
					t.Fatal(err)
				}
				if bad != "" {
					if m.cqs[2].producer != 0 || m.rdmaQPs[id].ud.consumer != 0 {
						t.Fatal("invalid receive consumed queue")
					}
					return
				}
				if m.cqs[2].producer != 1 || !bytes.Equal(mem.data[0x60000:0x60028], wire[14:54]) || !bytes.Equal(mem.data[0x60028:0x60028+len(payload)], payload) {
					t.Fatal("v1 receive GRH/payload/CQE")
				}
				if len(link.tx) != 1 {
					t.Fatal("UD sent ACK")
				}
			})
		}
	}
}

func TestRDMAVersion1WriteAndAck(t *testing.T) {
	m, mem, link := packetFixture(t)
	set(m.mkeys[1], "mkc", "rw", 1)
	q := &rdmaQP{state: 3}
	qpSet(q.context[:], 0x28, 24, 1)
	qpSet(q.context[:], 0x491, 1, 1)
	qpSet(q.context[:], 0xa8, 24, 17)
	m.rdmaQPs[23] = q
	var local, remote [16]byte
	local[0] = 0xfe
	local[1] = 0x80
	local[15] = 1
	remote = local
	remote[15] = 2
	copy(m.roceAddresses[0][:], local[:])
	m.roceAddresses[0][27] = 0
	copy(q.context[40:56], remote[:])
	p := roce.Packet{Version1: true, DestinationMAC: m.port.mac, SourceGID: remote, DestinationGID: local, Opcode: roce.WriteOnly, QPN: 23, Key: 0x144, Address: 0x60000, Length: 4, Payload: []byte{1, 2, 3, 4}}
	wire, err := roce.Encode(p)
	if err != nil {
		t.Fatal(err)
	}
	if err = m.receiveRDMA(wire); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(mem.data[0x60000:0x60004], p.Payload) || len(link.tx) != 1 {
		t.Fatal("v1 WRITE/ACK failed")
	}
	ack, err := roce.Decode(link.tx[0])
	if err != nil || !ack.Version1 || ack.SourceGID != local || ack.DestinationGID != remote || ack.QPN != 17 {
		t.Fatalf("ACK: %+v %v", ack, err)
	}
	clear(mem.data[0x60000:0x60004])
	p.PSN++
	p.SourceGID[0] ^= 1
	wire, _ = roce.Encode(p)
	if err = m.receiveRDMA(wire); err != nil {
		t.Fatal(err)
	}
	if !allZero(mem.data[0x60000:0x60004]) || len(link.tx) != 1 {
		t.Fatal("wrong peer GID reached RC")
	}
}
