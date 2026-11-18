//go:build !connectx9

// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"

	"github.com/NVIDIA/vmctl/devices/mlx5/shared/command"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/multiport"
)

func TestCheckpointCX9FourPlaneSharedFDBAndFreshPeerSessions(t *testing.T) {
	var models [4]*Model
	var memories [4]*memory
	var hosts, wires [4]*testLink
	var peers [4][4]*fdbPeer
	var queues [4][4][][]byte
	configure := func() {
		for i, m := range models {
			for j := range models {
				if i == j {
					continue
				}
				wire, err := multiport.NewWire(nil)
				if err != nil {
					t.Fatal(err)
				}
				peer := &fdbPeer{wire: wire, queue: &queues[i][j]}
				peers[i][j] = peer
				if err := m.ConfigureMultiportUplink(uint16(2+2*j), peer); err != nil {
					t.Fatal(err)
				}
				wire.Connect("peer")
			}
		}
	}
	pump := func() {
		for range 12 {
			for i := range models {
				for j, p := range peers[i] {
					if p == nil {
						continue
					}
					p.wire.Poll(p.send)
					for _, data := range queues[i][j] {
						peers[j][i].wire.Receive("peer", data)
					}
					queues[i][j] = nil
				}
			}
		}
	}
	for i := range models {
		m, mem, host, wire := managedFixture(t)
		m.enabled = false
		m.connectX9 = true
		m.plane = uint8(i)
		m.eswitchManager = true
		models[i], memories[i], hosts[i], wires[i] = m, mem, host, wire
	}
	configure()
	for _, m := range models {
		m.enabled = true
	}
	pump()
	master := models[0]
	create := make([]byte, 16)
	create[8], create[10] = 0x80, 2
	ownerStatus(t, master, 0x840, create, 16, 0)
	table, group := managedTable(t, master, 4, false, false)
	mustCommand(t, master, 0x936, managedRule(table, group, 0, 4, 0, 0, 4, 0, hostVport))
	var pending [4]*command.Pending
	for i := 1; i < 4; i++ {
		in := make([]byte, 64)
		in[16], in[28] = 4, 0x80
		binary.BigEndian.PutUint32(in[20:], table)
		binary.BigEndian.PutUint16(in[30:], 2)
		err := models[i].setRemoteRoot(in, make([]byte, 16))
		if !errors.As(err, &pending[i]) {
			t.Fatalf("root bind %d: %v", i, err)
		}
	}
	pump()
	for i := 1; i < 4; i++ {
		out := make([]byte, 16)
		if !pending[i].Poll(out) || out[0] != 0 {
			t.Fatal("root bind did not settle")
		}
	}
	ownerStatus(t, master, 0x844, make([]byte, 16), 16, 0)
	frame := ethernetFrame()
	models[1].forwardManaged(uplinkVport, 0, frame)
	if len(queues[1][0]) != 1 {
		t.Fatal("fixture did not queue shared-root packet")
	}
	oldPacket := bytes.Clone(queues[1][0][0])
	queues[1][0] = nil
	var data [4][]byte
	var savedWires [4][4]multiport.Checkpoint
	oldModels := models
	for i, m := range models {
		if err := m.Freeze(t.Context()); err != nil {
			t.Fatal(err)
		}
		var err error
		data[i], err = m.Serialize()
		if err != nil {
			t.Fatal(err)
		}
		for j, p := range peers[i] {
			if p != nil {
				savedWires[i][j], err = p.wire.Snapshot()
				if err != nil {
					t.Fatal(err)
				}
			}
		}
		fresh := &memory{data: bytes.Clone(memories[i].data), failRead: ^uint64(0), failWrite: ^uint64(0)}
		models[i] = checkpointTarget(t, m, fresh)
		memories[i] = fresh
		hosts[i], wires[i] = &testLink{}, &testLink{}
		models[i].RebindManagedLinks(hosts[i], wires[i])
	}
	configure()
	for i, m := range models {
		if err := m.Deserialize(data[i]); err != nil {
			t.Fatal(err)
		}
		for j, p := range peers[i] {
			if p != nil {
				commit, err := p.wire.PrepareRestore(savedWires[i][j])
				if err != nil {
					t.Fatal(err)
				}
				commit()
				p.wire.Connect("peer")
			}
		}
	}
	master = models[0]
	peers[0][1].wire.Receive("peer", oldPacket)
	if len(hosts[0].tx) != 0 {
		t.Fatal("restore admitted an old session before handshake")
	}
	pump()
	if !master.multiportState.Active() || !master.multiportVportLag || !master.peerRootPinned(table) {
		t.Fatal("shared-FDB mode/root leases lost")
	}
	peers[0][1].wire.Receive("peer", oldPacket)
	if len(hosts[0].tx) != 0 {
		t.Fatal("old session survived checkpoint handshake")
	}
	for i := 1; i < 4; i++ {
		models[i].forwardManaged(uplinkVport, 0, frame)
	}
	pump()
	if len(hosts[0].tx) != 3 {
		t.Fatalf("restored shared root delivered %d packets, expected 3", len(hosts[0].tx))
	}
	for _, packet := range hosts[0].tx {
		if !bytes.Equal(packet, frame) {
			t.Fatal("restored shared-root payload changed")
		}
	}
	for i, m := range oldModels {
		if m == models[i] || m.memory == models[i].memory {
			t.Fatal("restored model retained source instance/DMA")
		}
	}
	// The guest's read-only query sees its saved mode, without CREATE_LAG replay.
	out := ownerStatus(t, master, 0x842, make([]byte, 16), 16, 0)
	if out[8] != 0x80 || out[10] != 2 {
		t.Fatal("guest LAG mode changed")
	}
}
