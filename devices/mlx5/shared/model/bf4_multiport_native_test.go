//go:build !connectx9

// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: Apache-2.0
package model

import (
	"bytes"
	"encoding/binary"
	"github.com/nvidia-dev/vmctl/devices/mlx5/shared/functioncontrol"
	"github.com/nvidia-dev/vmctl/devices/mlx5/shared/functionpeer"
	"github.com/nvidia-dev/vmctl/devices/mlx5/shared/mpesw"
	"github.com/nvidia-dev/vmctl/pkg/device"
	"testing"
)

type multiportNativeBus struct {
	self     device.PeerID
	members  []device.PeerInfo
	remote   *multiportNativeBus
	messages []device.Message
}

func (b *multiportNativeBus) List() []device.PeerInfo {
	return append([]device.PeerInfo(nil), b.members...)
}
func (b *multiportNativeBus) TrySend(id device.PeerID, data []byte) device.SendResult {
	if b.remote == nil || id != b.remote.self {
		return device.SendUnauthorized
	}
	b.remote.messages = append(b.remote.messages, device.Message{From: b.self, Data: bytes.Clone(data)})
	return device.SendQueued
}
func (b *multiportNativeBus) TryReceive() (device.Message, bool) {
	if len(b.messages) == 0 {
		return device.Message{}, false
	}
	m := b.messages[0]
	b.messages = b.messages[1:]
	return m, true
}

func TestMultiportNativeChannelSharedRootAndMetadata(t *testing.T) {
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
	vf := &testLink{}
	if err := slave.SetRemoteVFInventory(2, 1); err != nil {
		t.Fatal(err)
	}
	if err := slave.SetRemoteVF(1, functioncontrol.VportSnapshot{Nonce: 99, Admin: 2, Up: true}, true, vf); err != nil {
		t.Fatal(err)
	}
	// Encode source-owner ingress metadata through ordinary firmware requests.
	header := mustCommand(t, slave, 0x940, metadataRequest(0x1234))
	acl, ag := ingressTable(t, slave, hostVport)
	mustCommand(t, slave, 0x936, ingressRule(acl, ag, hostVport, 1|0x40, header))
	fdb, fg := managedTable(t, master, 4, false, false)
	in := make([]byte, 64)
	in[16] = 4
	binary.BigEndian.PutUint32(in[20:], fdb)
	binary.BigEndian.PutUint32(in[24:], fg)
	mustCommand(t, master, 0x934, in)
	in = make([]byte, 1024)
	in[16] = 4
	binary.BigEndian.PutUint32(in[20:], fdb)
	binary.BigEndian.PutUint32(in[36:], 7)
	in[63] = 8
	binary.BigEndian.PutUint32(section(in, "create_flow_group_in", "match_criteria")[236:], 0xffff0000)
	fg = mustCommand(t, master, 0x933, in)
	pump()
	rule := foreignRule(fdb, fg, 0, hostVport, 0, 1, 4)
	binary.BigEndian.PutUint32(section(rule[64:], "flow_context", "match_value")[236:], 0x12340000)
	mustCommand(t, master, 0x936, rule)
	foreignRoot(t, slave, fdb, 2)
	beforeMaster, beforeSlave := bytes.Clone(memories[0].data), bytes.Clone(memories[1].data)
	slave.forwardManaged(hostVport, 0, ethernetFrame())
	if len(vf.tx) != 0 {
		t.Fatal("synchronous cross-owner output")
	}
	pump()
	if len(vf.tx) != 1 || !bytes.Equal(vf.tx[0], ethernetFrame()) {
		t.Fatal("native shared-FDB round trip or metadata match failed")
	}
	if !bytes.Equal(beforeMaster, memories[0].data) || !bytes.Equal(beforeSlave, memories[1].data) {
		t.Fatal("VF path modified another frontend's guest memory")
	}
	// Revocation after queued native traffic must be enforced at the owner.
	slave.forwardManaged(hostVport, 0, ethernetFrame())
	slave.vfVports[1].admin = 0
	pump()
	if len(vf.tx) != 1 {
		t.Fatal("queued native packet bypassed receiver policy")
	}
	// An unrelated role cannot replace the existing sibling's inventory.
	forged := mpesw.Packet{SourceOwner: 2, Deliver: true, Vport: 1, Hops: 1, TargetLease: 1, Frame: ethernetFrame()}
	if endpoints[0].SendMultiport(forged) {
		pump()
	}
	if len(vf.tx) != 1 {
		t.Fatal("unknown target lease delivered")
	}
	// Slave manager traffic aggregates through a separate NIC delivery message.
	match := packetMatch(ethernetFrame())
	set(match[64:], "fte_match_set_misc", "source_port", uplinkVport)
	set(match[64:], "fte_match_set_misc", "source_eswitch_owner_vhca_id", 4)
	packet := flowPacket{frame: ethernetFrame()}
	slave.deliverManagedFlow(&flowEntry{kind: 0, destination: managerVport}, match, &packet, 0)
	if nicReceived[0] != 0 {
		t.Fatal("aggregation called foreign owner synchronously")
	}
	pump()
	if nicReceived != [2]int{1, 0} {
		t.Fatal("native NIC aggregation envelope missing")
	}
	vportDestroy := request(memories[0], 1, mpesw.DestroyVport, 16)
	writeBE(t, models[0], 0x18, 2)
	if vportDestroy[63] != 1 {
		t.Fatal("vport teardown completed synchronously")
	}
	pump()
	if vportDestroy[63] != 0 || vportDestroy[32] != 0 || models[1].multiportForward.vportLAG {
		t.Fatal("vport teardown failed")
	}
	destroy := request(memories[0], 0, mpesw.Destroy, 16)
	writeBE(t, models[0], 0x18, 1)
	if destroy[63] != 1 || master.multiportForwardingActive() {
		t.Fatal("teardown ownership/local revocation")
	}
	pump()
	if destroy[63] != 0 || destroy[32] != 0 || slave.multiportForwardingActive() {
		t.Fatal("firmware sibling teardown")
	}
	if !modes[0].Begin(true, true) {
		t.Fatal("fresh activation")
	}
	pump()
	if done, status := modes[0].Result(); !done || status != 0 {
		t.Fatal("fresh activation did not complete")
	}
	endpoints[1].Reset()
	if slave.multiportForwardingActive() {
		t.Fatal("native reset retained slave authority")
	}
	pump()
	if master.multiportForwardingActive() {
		t.Fatal("native reset retained master authority")
	}

}
