//go:build !connectx9

// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/functionpeer"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/mpesw"
	"github.com/NVIDIA/vmctl/pkg/device"
	"testing"
)

func TestCheckpointBF4CoordinatedSharedFDB(t *testing.T) {
	a := &multiportNativeBus{self: "primary", members: []device.PeerInfo{{ID: "secondary", Port: "dpu-b", Connected: true}}}
	b := &multiportNativeBus{self: "secondary", members: []device.PeerInfo{{ID: "primary", Port: "dpu", Connected: true}}}
	a.remote, b.remote = b, a
	var models [2]*Model
	var memories [2]*memory
	var endpoints [2]*functionpeer.Endpoint
	var modes [2]*mpesw.Mode
	var nicReceived [2]int
	for i, bus := range []*multiportNativeBus{a, b} {
		m, mem, _, _ := managedFixture(t)
		m.enabled, m.initialized = false, false
		if err := m.ConfigurePlane(uint8(i)); err != nil {
			t.Fatal(err)
		}
		m.ConfigureFunction(true, true, 0x020000041001, nil)
		m.ConfigureESwitchManager(true)
		if err := m.ConfigureVFCapacity(2); err != nil {
			t.Fatal(err)
		}
		endpoint, err := functionpeer.NewPlane(bus, true, uint8(i))
		if err != nil {
			t.Fatal(err)
		}
		if err := endpoint.EnableMultiportChannel(func(p mpesw.Packet) {
			if p.NIC {
				nicReceived[i]++
			}
			m.ReceiveMultiport(p)
		}); err != nil {
			t.Fatal(err)
		}
		if err := m.ConfigureMultiportForwarding(endpoint); err != nil {
			t.Fatal(err)
		}
		mode, err := endpoint.ConfigureMultiportMode(func(native bool) byte {
			if !native {
				return 3
			}
			return m.SetMultiportForwarding(true)
		}, func() { m.SetMultiportForwarding(false) })
		if err != nil {
			t.Fatal(err)
		}
		modes[i] = mode
		vportMode, err := endpoint.ConfigureMultiportVportMode(func(token uint64) byte { return m.SetMultiportVportLAG(true, token) }, func() { m.SetMultiportVportLAG(false, 0) })
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			if err := m.ConfigureMultiportControl(mpesw.NewSharedBackend(mode, vportMode)); err != nil {
				t.Fatal(err)
			}
		}
		m.enabled, m.initialized = true, true
		m.setHostGate(true)
		models[i], memories[i], endpoints[i] = m, mem, endpoint
	}
	pump := func() {
		t.Helper()
		for range 12 {
			for i, e := range endpoints {
				if !e.PublishMultiportTargets(models[i].MultiportTargets()) {
					t.Fatal("target publication")
				}
				if err := e.Poll(); err != nil {
					t.Fatal(err)
				}
				if err := models[i].HandleEvents(); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	pump()
	for _, e := range endpoints {
		e.SetMultiportEnabled(true)
	}
	pump()
	create := request(memories[0], 0, mpesw.Create, 16)
	create[24], create[26] = 0x80, 2
	signDescriptor(create)
	writeBE(t, models[0], 0x18, 1)
	if create[63] != 1 {
		t.Fatal("LAG completed before native acknowledgment")
	}
	pump()
	if create[63] != 0 || create[32] != 0 || !modes[1].Active() {
		t.Fatalf("firmware activation: %x", create)
	}
	vportCreate := request(memories[0], 1, mpesw.CreateVport, 16)
	writeBE(t, models[0], 0x18, 2)
	if vportCreate[63] != 1 {
		t.Fatal("vport LAG completed before ACK")
	}
	pump()
	if vportCreate[63] != 0 || vportCreate[32] != 0 || !models[1].multiportForward.vportLAG {
		t.Fatal("coordinated vport LAG failed")
	}

	master, slave := models[0], models[1]
	fdb, fg := managedTable(t, master, 4, false, false)
	mustCommand(t, master, 0x936, managedRule(fdb, fg, 0, 4, hostVport, 0, 4, 0, uplinkVport))
	pump()
	foreignRoot(t, slave, fdb, 2)
	pump()
	sourceUplink := &testLink{}
	master.RebindManagedLinks(&testLink{}, sourceUplink)
	slave.forwardManaged(hostVport, 0, ethernetFrame())
	pump()
	if len(sourceUplink.tx) != 1 {
		t.Fatalf("source fixture did not forward: %d root=%+v", len(sourceUplink.tx), slave.multiportForward.root)
	}
	oldModels := models
	var snapshots [2][]byte
	var controls [2]json.RawMessage
	var freshMem [2]*memory
	for i, m := range models {
		if err := m.Freeze(t.Context()); err != nil {
			t.Fatal(err)
		}
		var err error
		snapshots[i], err = m.Serialize()
		if err != nil {
			t.Fatal(err)
		}
		controls[i], err = endpoints[i].Serialize()
		if err != nil {
			t.Fatal(err)
		}
		freshMem[i] = &memory{data: bytes.Clone(memories[i].data), failRead: ^uint64(0), failWrite: ^uint64(0)}
	}
	// Drop source-only messages; reopen endpoints and retain no old Go pointers.
	a.messages, b.messages = nil, nil
	for i, bus := range []*multiportNativeBus{a, b} {
		m := checkpointTarget(t, oldModels[i], freshMem[i])
		m.RebindManagedLinks(&testLink{}, &testLink{})
		models[i] = m
		memories[i] = freshMem[i]
		e, err := functionpeer.NewPlane(bus, true, uint8(i))
		if err != nil {
			t.Fatal(err)
		}
		if err = e.EnableMultiportChannel(m.ReceiveMultiport); err != nil {
			t.Fatal(err)
		}
		if err = m.ConfigureMultiportForwarding(e); err != nil {
			t.Fatal(err)
		}
		mode, err := e.ConfigureMultiportMode(func(native bool) byte { return m.SetMultiportForwarding(true) }, func() { m.SetMultiportForwarding(false) })
		if err != nil {
			t.Fatal(err)
		}
		vport, err := e.ConfigureMultiportVportMode(func(token uint64) byte { return m.SetMultiportVportLAG(true, token) }, func() { m.SetMultiportVportLAG(false, 0) })
		if err != nil {
			t.Fatal(err)
		}
		modes[i] = mode
		if i == 0 {
			if err = m.ConfigureMultiportControl(mpesw.NewSharedBackend(mode, vport)); err != nil {
				t.Fatal(err)
			}
		}
		if err = m.Deserialize(snapshots[i]); err != nil {
			t.Fatal(err)
		}
		commit, err := e.PrepareRestore(controls[i])
		if err != nil {
			t.Fatal(err)
		}
		commit()
		if err = e.ResumeCheckpoint(); err != nil {
			t.Fatal(err)
		}
		endpoints[i] = e
	}
	pump()
	for i, m := range models {
		if !m.multiportForwardingActive() || !m.multiportForward.vportLAG || !modes[i].Active() {
			t.Fatalf("plane %d lost coordinated mode after fresh handshake", i)
		}
		if m.multiportForward.link != endpoints[i] {
			t.Fatal("restored source transport pointer")
		}
	}

	master, slave = models[0], models[1]
	out := make([]byte, 16)
	in := make([]byte, 16)
	binary.BigEndian.PutUint16(in, mpesw.Query)
	if status := master.multiport.Command(mpesw.Query, in, out); status != 0 || out[11] != 1 {
		t.Fatalf("query restored LAG: status=%d out=%x", status, out)
	}
	uplink := &testLink{}
	master.RebindManagedLinks(&testLink{}, uplink)
	slave.forwardManaged(hostVport, 0, ethernetFrame())
	pump()
	if len(uplink.tx) != 1 || !bytes.Equal(uplink.tx[0], ethernetFrame()) {
		t.Fatalf("restored native shared FDB delivered %d packets", len(uplink.tx))
	}
	// A normal sibling disconnect still revokes the restored graph.
	b.members = nil
	pump()
	if slave.multiportForwardingActive() || modes[1].Active() {
		t.Fatal("disconnect retained checkpoint forwarding authority")
	}
}
