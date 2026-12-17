// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/pcc"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/roce"
	"testing"
	"time"
)

func configurationRoundTrip(t *testing.T, m *Model, mem *memory) (*Model, *memory, *testLink) {
	t.Helper()
	if err := m.Freeze(t.Context()); err != nil {
		t.Fatal(err)
	}
	data, err := m.SerializeConfiguration()
	if err != nil {
		t.Fatal(err)
	}
	fresh := &memory{data: bytes.Clone(mem.data)}
	target := checkpointTarget(t, m, fresh)
	link := &testLink{}
	target.link = link
	if err := target.Deserialize(data); err != nil {
		t.Fatal(err)
	}
	if err := m.Resume(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := target.Resume(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { m.stopCheckpointTimers(); target.stopCheckpointTimers() })
	return target, fresh, link
}
func TestCheckpointConfigurationDropsUDPayloadPreservesQueues(t *testing.T) {
	m, mem, link, id := udFixture(t)
	postUDSend(m, mem, id, true)
	postUDReceive(mem, 0, 100, 0x144)
	link.blocked = true
	if err := m.pumpRDMA(); err != nil {
		t.Fatal(err)
	}
	original := m.rdmaQPs[id]
	if original.send == nil || len(original.send.frames) != 1 {
		t.Fatal("fixture lacks buffered datagram")
	}
	wantContext, wantRing := original.context, original.ring
	target, _, freshLink := configurationRoundTrip(t, m, mem)
	q := target.rdmaQPs[id]
	if q.context != wantContext || q.ring.LogSize != wantRing.LogSize || q.ud == nil || len(target.cqs) != len(m.cqs) {
		t.Fatal("queue configuration lost")
	}
	if q.send == nil || len(q.send.frames) != 0 || q.send.failure == 0 {
		t.Fatal("buffered datagram not replaced by CQ retirement")
	}
	if len(original.send.frames) != 1 || original.send.failure != 0 {
		t.Fatal("source state changed by capture")
	}
	if err := target.pumpRDMA(); err != nil {
		t.Fatal(err)
	}
	if len(freshLink.tx) != 0 || q.send != nil || target.cqs[1].producer != 1 {
		t.Fatal("restore replayed a datagram or lost its completion")
	}
}
func TestCheckpointConfigurationDropsPCCReplyPreservesProfile(t *testing.T) {
	m, mem, _ := packetFixture(t)
	m.pccReactionPoint = true
	responder, err := pcc.NewResponder(256, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	m.pccResponder = responder
	path := roce.Packet{SourceMAC: [6]byte{2, 0, 0, 0, 0, 1}, DestinationMAC: m.port.mac, SourceIP: [4]byte{192, 0, 2, 1}, DestinationIP: [4]byte{192, 0, 2, 2}}
	request, err := pcc.Request(path, dpa.PCCProbeID{Owner: 1, Process: 2, Sequence: 3})
	if err != nil {
		t.Fatal(err)
	}
	if err := responder.Enqueue(request, time.Now(), 7); err != nil {
		t.Fatal(err)
	}
	target, _, link := configurationRoundTrip(t, m, mem)
	if !target.pccReactionPoint || target.pccResponder == nil || target.pccResponder.Pending() != 0 || responder.Pending() != 1 {
		t.Fatal("PCC programming lost, reply retained, or source changed")
	}
	if err := target.pumpRDMA(); err != nil {
		t.Fatal(err)
	}
	if len(link.tx) != 0 {
		t.Fatal("saved reply transmitted")
	}
}
func TestCheckpointConfigurationPreserves49DPAThreadsAndFreshWindow(t *testing.T) {
	m, mem, uid, _, _, key, _, _ := counterASOFixture(t)
	raw := mailboxDPAImage()
	instructions := []uint32{0x02a00593, 0x00b53023, 0x00000513, 0x00000893, 0x00000073}
	binary.LittleEndian.PutUint64(raw[96:], uint64(len(instructions)*4))
	binary.LittleEndian.PutUint64(raw[104:], 32)
	for i, v := range instructions {
		binary.LittleEndian.PutUint32(raw[128+i*4:], v)
	}
	if err := mem.Write(0x60000, raw); err != nil {
		t.Fatal(err)
	}
	req := hwsRequest(uid, dpa.ProcessObject, 0, 272)
	binary.BigEndian.PutUint32(req[32:], key)
	binary.BigEndian.PutUint32(req[36:], uint32(len(raw)))
	binary.BigEndian.PutUint64(req[40:], 0x100000000)
	pid := mustCommand(t, m, dpa.CreateObject, req)
	allocation := hwsRequest(uid, dpa.MemoryObject, 0, 80)
	binary.BigEndian.PutUint32(allocation[32:], pid)
	mid := mustCommand(t, m, dpa.CreateObject, allocation)
	reply := ownerStatus(t, m, dpa.QueryObject, hwsRequest(uid, dpa.MemoryObject, mid, 16), 80, 0)
	address := binary.BigEndian.Uint64(reply[40:])
	var first uint32
	for i := 0; i < 49; i++ {
		create := hwsRequest(uid, dpa.ThreadObject, 0, 144)
		binary.BigEndian.PutUint32(create[32:], pid)
		binary.BigEndian.PutUint64(create[40:], 0x40000000)
		binary.BigEndian.PutUint64(create[48:], address)
		binary.BigEndian.PutUint64(create[72:], address)
		tid := mustCommand(t, m, dpa.CreateObject, create)
		if i == 0 {
			first = tid
		}
		start := hwsRequest(uid, dpa.ThreadObject, tid, 144)
		binary.BigEndian.PutUint64(start[16:], 1)
		binary.BigEndian.PutUint32(start[56:], 0x100)
		ownerStatus(t, m, 0xa01, start, 16, 0)
	}
	if err := m.notifyDPAThread(uid, first); err != nil {
		t.Fatal(err)
	}
	uarReq := hwsRequest(uid, dpa.UARObject, 0, 80)
	binary.BigEndian.PutUint32(uarReq[36:], pid)
	uar := mustCommand(t, m, dpa.CreateObject, uarReq)
	outbox := hwsRequest(uid, dpa.OutboxObject, 0, 80)
	binary.BigEndian.PutUint32(outbox[32:], pid)
	binary.BigEndian.PutUint32(outbox[36:], uar)
	binary.BigEndian.PutUint32(outbox[40:], 7)
	mustCommand(t, m, dpa.CreateObject, outbox)
	pd := get32(m.mkeys[key>>8], "mkc", "pd")
	window := hwsRequest(uid, dpa.WindowObject, 0, 80)
	binary.BigEndian.PutUint32(window[32:], pd)
	binary.BigEndian.PutUint32(window[36:], pid)
	mustCommand(t, m, dpa.CreateObject, window)
	target, fresh, _ := configurationRoundTrip(t, m, mem)
	if len(target.dpaThreads) != 49 || len(target.dpaUARs) != 1 || len(target.dpaOutboxes) != 1 || len(target.dpaWindows) != 1 || target.dpaProcessIDs[pid] != m.dpaProcessIDs[pid] {
		t.Fatal("DPA allocation identities lost")
	}
	if target.dpaThreads[first].state == m.dpaThreads[first].state {
		t.Fatal("source thread pointer retained")
	}
	if err := target.HandleEvents(); err != nil {
		t.Fatal(err)
	}
	var result [8]byte
	if err := target.dpaProcesses.Read(uid, target.dpaProcessIDs[pid], address, result[:]); err != nil || binary.LittleEndian.Uint64(result[:]) != 42 {
		t.Fatal("restored DPA program failed", result, err)
	}
	if err := m.dpaProcesses.Read(uid, m.dpaProcessIDs[pid], address, result[:]); err != nil || binary.LittleEndian.Uint64(result[:]) != 0 {
		t.Fatal("restored execution changed source", result, err)
	}
	var capability dpa.HostWindow
	if err := target.dpaProcesses.ValidateCheckpointCapabilities(func(uint16, dpa.Handle, dpa.Outbox) error { return nil }, func(_ uint16, _ dpa.Handle, w dpa.HostWindow) error { capability = w; return nil }); err != nil {
		t.Fatal(err)
	}
	if capability == nil {
		t.Fatal("lost window capability")
	}
	if err := capability.Write(key, 0x100000ff0, []byte("fresh DMA")); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(fresh.data[0x60ff0:0x60ff9], []byte("fresh DMA")) || bytes.Equal(mem.data[0x60ff0:0x60ff9], []byte("fresh DMA")) {
		t.Fatal("DPA window retained source DMA")
	}
}

// Called by the public SDK fixture after real PCC_CONFIG admission. Its actual
// interpreted worker must continue processing new traffic on fresh capabilities.
func verifyPublicPCCConfigurationCheckpoint(t *testing.T, m *Model, mem *memory, configID, tid, cqn uint32) {
	target, fresh, link := configurationRoundTrip(t, m, mem)
	config := target.pccConfigs[configID]
	binding := config.binding
	q := target.rdmaQPs[0xf00000]
	if binding == nil || binding == m.pccConfigs[configID].binding || binding.processes != target.dpaProcesses || q.pacer != binding.pacers[0xf00000] || q.pccTX.binding != binding {
		t.Fatal("PCC resource alias or destination binding lost")
	}
	before := target.dpaThreads[tid].state.Retired
	frame, err := roce.Encode(roce.Packet{Opcode: roce.WriteOnly, QPN: 0xf00000, AckRequest: true, Length: 1424, Payload: make([]byte, 1424)})
	if err != nil {
		t.Fatal(err)
	}
	if !target.transmitRDMAFrame(q, time.Now(), frame) {
		t.Fatal("restored PCC rejected new traffic")
	}
	for i := 0; i < 100; i++ {
		if err := target.HandleEvents(); err != nil {
			t.Fatal(err)
		}
		if binding.events.Pending() == 0 && target.cqs[cqn].armed {
			break
		}
	}
	if binding.events.Pending() != 0 || !target.cqs[cqn].armed || target.dpaThreads[tid].state.Retired <= before || len(link.tx) != 1 {
		t.Fatal("restored public DPA worker did not process new traffic")
	}
	// A subsequent capture discards outstanding network probes, while its
	// restored transport must admit a fresh probe using a new sequence identity.
	copy(target.roceAddresses[0][12:16], []byte{192, 0, 2, 1})
	target.roceAddresses[0][27] = 2
	copy(q.context[52:56], []byte{192, 0, 2, 2})
	copy(q.context[62:68], []byte{2, 3, 4, 5, 6, 7})
	if err := binding.queueProbe(target, 0xf00000, time.Now()); err != nil {
		t.Fatal(err)
	}
	next, _, _ := configurationRoundTrip(t, target, fresh)
	nextBinding := next.pccConfigs[configID].binding
	if nextBinding.probes.Pending() != 0 || nextBinding.probeWire.Pending() != 0 || binding.probes.Pending() != 1 {
		t.Fatal("pending probes retained or source changed")
	}
	if err := nextBinding.queueProbe(next, 0xf00000, time.Now()); err != nil {
		t.Fatal("restored probe tracker unusable", err)
	}
	// Teardown must find the exact restored pacer/QP identities.
	ownerStatus(t, target, dpa.DestroyObject, hwsRequest(config.owner, dpa.PCCConfigObject, configID, 16), 16, 0)
	if q.pacer != nil || q.pccTX != nil {
		t.Fatal("restored PCC configuration teardown lost ownership")
	}
}

func TestCheckpointConfigurationRetiresAcceptedUDWithoutPayload(t *testing.T) {
	m, mem, link, id := udFixture(t)
	postUDSend(m, mem, id, true)
	m.cqs[1].producer = 4
	if err := m.pumpRDMA(); err != nil {
		t.Fatal(err)
	}
	if len(link.tx) != 1 || m.rdmaQPs[id].send == nil || !m.rdmaQPs[id].send.acknowledged {
		t.Fatal("fixture lacks pending successful completion")
	}
	target, fresh, newLink := configurationRoundTrip(t, m, mem)
	if len(target.rdmaQPs[id].send.frames) != 0 {
		t.Fatal("accepted payload retained")
	}
	binary.BigEndian.PutUint32(fresh.data[0x30000:], 4)
	if err := target.pumpRDMA(); err != nil {
		t.Fatal(err)
	}
	if len(newLink.tx) != 0 || target.cqs[1].producer != 5 || target.rdmaQPs[id].send != nil {
		t.Fatal("accepted send replayed or completion lost")
	}
}

func TestCheckpointConfigurationDropsEthernetBatchPreservesCompletion(t *testing.T) {
	m, mem, sq, _ := sendReuseFixture(t, 64054, 8948)
	for key, obj := range m.objects {
		if obj == sq {
			delete(m.objects, key)
		}
	}
	m.objects[resourceKey{0x904, 1}] = sq
	link := &partialSendLink{limit: 2}
	m.SetPacketLink(link)
	postReuseSend(mem, sq)
	if done, err := m.transmit(1, sq); err != nil || done || len(sq.pending) < 3 {
		t.Fatal("fixture lacks buffered Ethernet batch", err)
	}
	target, _, newLink := configurationRoundTrip(t, m, mem)
	restored := target.objects[resourceKey{0x904, 1}]
	if restored.pending == nil || len(restored.pending) != 0 || len(restored.pendingTX) != 0 || len(sq.pending) < 3 {
		t.Fatal("packet buffers persisted or source changed")
	}
	if done, err := target.transmit(1, restored); err != nil || !done {
		t.Fatal("dropped batch failed to retire", err)
	}
	if len(newLink.tx) != 0 || target.cqs[1].producer != 1 || restored.consumer != 1 {
		t.Fatal("old Ethernet frames replayed or completion lost")
	}
}

func TestCheckpointDPAInvalidBudgetRejectedAtomically(t *testing.T) {
	m, _ := newTestModel(t)
	m.userContexts[7] = true
	p, err := dpa.NewProcesses(8, 256, 64<<20, 512<<20)
	if err != nil {
		t.Fatal(err)
	}
	id, err := p.Create(7)
	if err != nil {
		t.Fatal(err)
	}
	m.dpaProcesses = p
	m.dpaProcessIDs = map[uint32]dpa.Handle{1: id}
	m.nextDPAProcessID = 1
	data, err := m.SerializeConfiguration()
	if err != nil {
		t.Fatal(err)
	}
	var state modelCheckpoint
	if err := json.Unmarshal(data, &state); err != nil {
		t.Fatal(err)
	}
	found := false
	for i, n := range state.Graph.Nodes {
		if n.Kind == "dpa.Processes" {
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(n.Data, &fields); err != nil {
				t.Fatal(err)
			}
			fields["maxRegions"] = json.RawMessage(`0`)
			state.Graph.Nodes[i].Data, err = json.Marshal(fields)
			if err != nil {
				t.Fatal(err)
			}
			found = true
		}
	}
	if !found {
		t.Fatal("missing process graph")
	}
	bad, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	target, mem := newTestModel(t)
	target.queue = 0x1234
	if err := target.Deserialize(bad); err == nil {
		t.Fatal("invalid DPA budget accepted")
	}
	if target.queue != 0x1234 || target.dpaProcesses != nil || target.memory != mem {
		t.Fatal("failed restore published partial state")
	}
}
