//go:build !connectx9

// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package model

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/multiport"
	"testing"
)

// Use the shared managed fixture with the CX9 runtime profile. Every edge uses
// the real asynchronous wire protocol; no callback enters another model.
func TestCX9FourPlaneSharedFDB(t *testing.T) {
	var models [4]*Model
	var memories [4]*memory
	var hosts [4]*testLink
	var wires [4]*testLink
	var peers [4][4]*fdbPeer
	var queues [4][4][][]byte
	for i := range models {
		m, mem, host, wire := managedFixture(t)
		wires[i] = wire
		memories[i] = mem
		m.enabled = false
		m.connectX9, m.eswitchManager, m.plane = true, true, uint8(i)
		models[i], hosts[i] = m, host
	}
	for i, m := range models {
		for j := range models {
			if i == j {
				continue
			}
			wire, err := multiport.NewWire(nil)
			if err != nil {
				t.Fatal(err)
			}
			p := &fdbPeer{wire: wire, queue: &queues[i][j]}
			peers[i][j] = p
			wire.Connect("peer")
			if err := m.ConfigureMultiportUplink(uint16(2+2*j), p); err != nil {
				t.Fatal(err)
			}
		}
		if get(m.caps[:], "cmd_hca_cap", "num_lag_ports") != 4 {
			t.Fatal("four-port capabilities absent")
		}
		m.enabled = true
	}
	pump := func() {
		for range 12 {
			for i := range models {
				for j, p := range peers[i] {
					if p != nil {
						p.wire.Poll(p.send)
						for _, wire := range queues[i][j] {
							peers[j][i].wire.Receive("peer", wire)
						}
						queues[i][j] = nil
					}
				}
			}
		}
	}
	pump()
	frame := ethernetFrame()
	for i, m := range models {
		for j := range models {
			if i == j {
				continue
			}
			owner := uint16(2 + 2*j)
			param := make([]byte, 16)
			binary.BigEndian.PutUint16(param, owner)
			binary.BigEndian.PutUint16(param[2:], hostVport)
			param[4] = 0x80
			if !m.validSTCDestination(0x85, param) {
				t.Fatalf("HWS owner %d rejected", owner)
			}
			if !m.validRemoteDestination(hostVport, owner) {
				t.Fatalf("%d -> %d rejected", i, j)
			}
			packet := &flowPacket{frame: bytes.Clone(frame)}
			m.deliverManagedFlow(&flowEntry{destination: hostVport, destinationOwner: owner, destinationEpoch: m.remoteDestinationEpoch(hostVport, owner)}, packetMatch(frame), packet, 0)
		}
	}
	pump()
	for i, h := range hosts {
		if len(h.tx) != 3 {
			t.Fatalf("host %d received %d, want 3", i, len(h.tx))
		}
		for _, got := range h.tx {
			if !bytes.Equal(got, frame) {
				t.Fatal("payload changed")
			}
		}
	}
	// Three slaves independently pin the same master's FDB. Releasing one must
	// not release the other two references or permit table destruction.
	master := models[0]
	// Exact CREATE_FLOW_TABLE captured at mlx5_cmd_exec during MPESW activation.
	// Egress ACL for manager vport 0xfffe, log_size 7; this was rejected by CX9.
	captured, err := hex.DecodeString("09300000000000008000fffe00000000020000000000000000000007000000000000000000000000000000000000000000000000000000000000000000000000")
	if err != nil {
		t.Fatal(err)
	}
	mustCommand(t, master, 0x930, captured)

	create := make([]byte, 16)
	create[8], create[10] = 0x80, 2
	ownerStatus(t, master, 0x840, create, 16, 0)
	table, group := managedTable(t, master, 4, false, false)
	mustCommand(t, master, 0x936, managedRule(table, group, 0, 4, 0, 0, 4, 0, hostVport))
	// Exercise the guest command ownership boundary, not just dispatch:
	// ACK processing alone must not release the command until the model polls it.
	for i := 1; i < 4; i++ {
		mem := memories[i]
		d := request(mem, 0, 0x92f, 16)
		binary.BigEndian.PutUint32(d[4:8], 64)
		binary.BigEndian.PutUint64(d[8:16], 0x4000)
		chain(mem, 0x4000, 48, d[60])
		mem.data[0x4000] = 4
		binary.BigEndian.PutUint32(mem.data[0x4004:], table)
		mem.data[0x400c] = 0x80
		binary.BigEndian.PutUint16(mem.data[0x400e:], 2)
		signDescriptor(d)
		if err := models[i].execute(0x1000); err != nil {
			t.Fatal(err)
		}
		if d[63]&1 == 0 || len(models[i].pendingPeerCommands) != 1 {
			t.Fatal("root command was not deferred")
		}
	}
	// A second peer must not pin another FDB while the first bind is pending.
	competing := make([]byte, 64)
	competing[16], competing[28] = 4, 0x80
	binary.BigEndian.PutUint32(competing[20:24], table)
	binary.BigEndian.PutUint16(competing[30:32], 6)
	ownerStatus(t, models[1], 0x92f, competing, 16, 6)
	// Local root replacement must also wait for the outstanding peer ACK.
	competing[28] = 0
	clear(competing[30:32])
	ownerStatus(t, models[1], 0x92f, competing, 16, 6)
	pump()
	for i := 1; i < 4; i++ {
		if err := models[i].PollMultiportCommands(); err != nil {
			t.Fatal(err)
		}
		d := memories[i].data[0x1000:0x1040]
		if d[63] != 0 || d[32] != 0 || models[i].remoteRoot != table || models[i].remoteRootOwner != 2 {
			t.Fatalf("plane %d root completion: %x", i, d)
		}
	}
	for i := 1; i < 4; i++ {
		if status := master.bindPeerRootFrom(uint16(2+2*i), table, uint64(i)); status != 0 {
			t.Fatal(status)
		}
	}
	if status := master.bindPeerRootFrom(4, 0, 4); status != 0 {
		t.Fatal(status)
	}
	if !master.peerRootPinned(table) {
		t.Fatal("one release discarded other root pins")
	}
	for i := 2; i < 4; i++ {
		packet := multiport.Packet{Kind: multiport.FDBPacket, Hops: 1, Table: table, RootToken: uint64(i), Frame: frame}
		master.receiveMultiportPacketFrom(uint16(2+2*i), packet)
	}
	if len(hosts[0].tx) != 5 {
		t.Fatal("remaining peers failed to execute shared root")
	}
	// A token belonging to another peer is not authority over this root.
	master.receiveMultiportPacketFrom(6, multiport.Packet{Kind: multiport.FDBPacket, Hops: 1, Table: table, RootToken: 3, Frame: frame})
	if len(hosts[0].tx) != 5 {
		t.Fatal("cross-peer root token accepted")
	}
	stale := &flowEntry{destination: hostVport, destinationOwner: 6, destinationEpoch: master.remoteDestinationEpoch(hostVport, 6)}
	peers[0][2].wire.Reset()
	pump()
	master.deliverManagedFlow(stale, packetMatch(frame), &flowPacket{frame: frame}, 0)
	pump()
	if len(hosts[2].tx) != 3 {
		t.Fatal("stale peer rule survived reset")
	}
	if !master.peerRootPinned(table) {
		t.Fatal("peer reset removed unaffected peer root")
	}
	peers[0][1].wire.Connect("")
	master.ReceiveMultiportUplinkFrom(8, frame)
	if len(wires[0].tx) != 1 {
		t.Fatal("unrelated peer disconnect blocked valid wire receive")
	}
	master.ReceiveMultiportUplinkFrom(4, frame)
	if len(wires[0].tx) != 1 {
		t.Fatal("disconnected peer delivered wire packet")
	}
	if master.validRemoteDestination(hostVport, 10) {
		t.Fatal("foreign owner accepted")
	}
}

func TestCX9SharedSwitchIdentityRequiresCompleteMultiport(t *testing.T) {
	const board = uint64(0x020000095001)
	for plane := uint8(0); plane < 4; plane++ {
		m, _ := newTestModel(t)
		m.connectX9 = true
		if err := m.ConfigurePlane(plane); err != nil {
			t.Fatal(err)
		}
		m.ConfigureFunction(true, true, board, nil)
		m.ConfigureESwitchManager(true)
		independent := board ^ (uint64(plane) << 56)
		if get(m.port.context[:], "nic_vport_context", "system_image_guid") != independent {
			t.Fatalf("plane %d shared a switch ID without multiport configuration", plane)
		}
		remaining := 3
		for sibling := uint8(0); sibling < 4; sibling++ {
			if sibling == plane {
				continue
			}
			wire, err := multiport.NewWire(nil)
			if err != nil {
				t.Fatal(err)
			}
			var packets [][]byte
			if err := m.ConfigureMultiportUplink(2+2*uint16(sibling), &fdbPeer{wire: wire, queue: &packets}); err != nil {
				t.Fatal(err)
			}
			remaining--
			want := independent
			if remaining == 0 {
				want = board
			}
			if get(m.port.context[:], "nic_vport_context", "system_image_guid") != want {
				t.Fatalf("plane %d peers remaining %d: wrong switch identity", plane, remaining)
			}
			if (m.multiportFDB != nil) != (remaining == 0) {
				t.Fatal("shared FDB exposed before complete transport configuration")
			}
		}
		m.Reset()
		if get(m.port.context[:], "nic_vport_context", "system_image_guid") != board || get(m.port.context[:], "nic_vport_context", "node_guid") != board || m.deviceGUID != board {
			t.Fatalf("plane %d reset lost configured shared switch or board identity", plane)
		}
		if err := m.DeclareSFs(); err != nil {
			t.Fatal(err)
		}
		m.enabled, m.initialized = true, true
		mustCommand(t, m, 0x113, sfRequest(SFBaseID, 16))
		child := m.sfs[0].model
		if get(child.port.context[:], "nic_vport_context", "system_image_guid") != board {
			t.Fatalf("plane %d SF did not inherit the configured shared switch", plane)
		}
		child.Reset()
		if get(child.port.context[:], "nic_vport_context", "system_image_guid") != board {
			t.Fatalf("plane %d SF reset lost its parent switch identity", plane)
		}
	}
}

func TestCX9MultiportCompletionRefreshesExistingSFs(t *testing.T) {
	const board = uint64(0x020000095001)
	for plane := uint8(0); plane < 4; plane++ {
		for _, boundBeforeAllocation := range []int{0, 2} {
			t.Run(fmt.Sprintf("plane%d/%d-peers-before-sfs", plane, boundBeforeAllocation), func(t *testing.T) {
				m, _ := newTestModel(t)
				m.connectX9 = true
				if err := m.ConfigurePlane(plane); err != nil {
					t.Fatal(err)
				}
				m.ConfigureFunction(true, true, board, nil)
				m.ConfigureESwitchManager(true)
				if err := m.DeclareSFs(); err != nil {
					t.Fatal(err)
				}
				var owners []uint16
				for sibling := uint16(0); sibling < 4; sibling++ {
					if sibling != uint16(plane) {
						owners = append(owners, 2+2*sibling)
					}
				}
				bind := func(owner uint16) {
					t.Helper()
					wire, err := multiport.NewWire(nil)
					if err != nil {
						t.Fatal(err)
					}
					var packets [][]byte
					if err := m.ConfigureMultiportUplink(owner, &fdbPeer{wire: wire, queue: &packets}); err != nil {
						t.Fatal(err)
					}
				}
				for _, owner := range owners[:boundBeforeAllocation] {
					bind(owner)
				}
				enable := make([]byte, 16)
				enable[8] = 0x80
				mustCommand(t, m, opEnableHCA, enable)
				mustCommand(t, m, 0x102, make([]byte, 16))
				var children [2]*Model
				var contexts [2][256]byte
				for i := range children {
					mustCommand(t, m, opAllocSF, sfRequest(SFBaseID+uint16(i), 16))
					children[i] = m.sfs[i].model
					contexts[i] = children[i].port.context
				}
				// Reach the inactive state through accepted firmware operations. Existing
				// SFs survive this sequence, so completion must update them in place.
				mustCommand(t, m, 0x103, make([]byte, 16))
				mustCommand(t, m, opDisableHCA, enable)
				for _, owner := range owners[boundBeforeAllocation:] {
					bind(owner)
				}
				if m.multiportFDB == nil || get(m.port.context[:], "nic_vport_context", "system_image_guid") != board {
					t.Fatal("complete sibling configuration did not expose the shared FDB")
				}
				for i, child := range children {
					expected := contexts[i]
					set(expected[:], "nic_vport_context", "system_image_guid", board)
					if m.sfs[i].model != child || child.port.context != expected || m.sfs[i].Value != sfAllocated {
						t.Fatalf("SF %d did not inherit the shared ID without resetting its state", i)
					}
				}
			})
		}
	}
}
