// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
	"testing"
)

func TestDPADeviceKeyMailboxAndTransfer(t *testing.T) {
	t.Run("immediate", func(t *testing.T) { testDPADeviceKeyMailboxAndTransfer(t, false) })
	t.Run("staged", func(t *testing.T) { testDPADeviceKeyMailboxAndTransfer(t, true) })
}
func testDPADeviceKeyMailboxAndTransfer(t *testing.T, staged bool) {
	m, mem, uid, hostUAR, _, hostKey, _, hostMID := counterASOFixture(t)
	raw := mailboxDPAImage()
	binary.LittleEndian.PutUint64(raw[96:], 12)
	binary.LittleEndian.PutUint64(raw[104:], 32)
	for i, instruction := range []uint32{0x00000513, 0x00000893, 0x00000073} {
		binary.LittleEndian.PutUint32(raw[128+i*4:], instruction)
	}
	if err := mem.Write(0x60000, raw); err != nil {
		t.Fatal(err)
	}
	process := hwsRequest(uid, dpa.ProcessObject, 0, 272)
	binary.BigEndian.PutUint32(process[32:], hostKey)
	binary.BigEndian.PutUint32(process[36:], uint32(len(raw)))
	binary.BigEndian.PutUint64(process[40:], 0x100000000)
	pid := mustCommand(t, m, dpa.CreateObject, process)
	dumem, base, size, err := m.dpaProcesses.DUMEM(uid, m.dpaProcessIDs[pid])
	if err != nil {
		t.Fatal(err)
	}
	pd := get32(m.mkeys[hostKey>>8], "mkc", "pd")
	// Public flexio_prm_create_mkey capture: mode8, local read/write, all-QPN.
	prefix, err := hex.DecodeString("0200000000000000000000004000000008000c00ffffff00000000000000000700000001000020000000000000004000")
	if err != nil {
		t.Fatal(err)
	}
	create := make([]byte, 272)
	copy(create, prefix)
	binary.BigEndian.PutUint16(create[2:], uid)
	set(create[16:80], "mkc", "pd", uint64(pd))
	set(create[16:80], "mkc", "mkey_7_0", 0x5a)
	set(create[16:80], "mkc", "start_addr", base)
	set(create[16:80], "mkc", "len", size)
	binary.BigEndian.PutUint32(create[100:], dumem)
	keyID := mustCommand(t, m, 0x200, create)
	key := keyID<<8 | 0x5a
	data := []byte{7, 8, 9, 10}
	if err := m.transferDeviceKey(uid, key, pd, base+32, data, true); err == nil {
		t.Fatal("unallocated DUMEM accepted")
	}
	allocation := hwsRequest(uid, dpa.MemoryObject, 0, 80)
	binary.BigEndian.PutUint32(allocation[32:], pid)
	aid := mustCommand(t, m, dpa.CreateObject, allocation)
	if err := m.transferDeviceKey(uid, key, pd, base+32, data, true); err != nil {
		t.Fatal(err)
	}
	if _, _, err := m.deviceKeyRange(uid, key, pd, base+32, uint64(len(data)), true); err != nil {
		t.Fatal(err)
	}
	if _, _, err := m.deviceKeyRange(uid, key, pd, base+32, ^uint64(0), true); err == nil {
		t.Fatal("overflow preflight")
	}
	got := make([]byte, 4)
	if err := m.dpaProcesses.Read(uid, m.dpaProcessIDs[pid], base+32, got); err != nil || !bytes.Equal(got, data) {
		t.Fatal(got, err)
	}
	if err := m.transferDeviceKey(uid, key, pd, base+32, got, false); err != nil || !bytes.Equal(got, data) {
		t.Fatal(got, err)
	}

	// Control-copy keys must move real bytes in both directions, while a
	// revoked/wrong-owner or out-of-range key leaves destination unchanged.
	if err := mem.Write(0x60300, []byte("copy")); err != nil {
		t.Fatal(err)
	}
	if err := m.copyOwnedKeys(uid, pd, hostKey, 0x100000300, key, base+48, 4); err != nil {
		t.Fatal(err)
	}
	if err := m.copyOwnedKeys(uid, pd, key, base+48, hostKey, 0x100000308, 4); err != nil {
		t.Fatal(err)
	}
	if string(mem.data[0x60308:0x6030c]) != "copy" {
		t.Fatal("copy lost bytes")
	}
	for _, bad := range []struct {
		owner   uint16
		key     uint32
		address uint64
	}{{uid + 1, key, base + 48}, {uid, key ^ 1, base + 48}, {uid, key, base + size - 2}} {
		if err := m.copyOwnedKeys(bad.owner, pd, bad.key, bad.address, hostKey, 0x100000308, 4); err == nil {
			t.Fatal("unowned copy accepted")
		}
		if string(mem.data[0x60308:0x6030c]) != "copy" {
			t.Fatal("invalid copy changed destination")
		}
	}
	set(m.mkeys[key>>8], "mkc", "lw", 0)
	if err := m.copyOwnedKeys(uid, pd, hostKey, 0x100000300, key, base+48, 4); err == nil {
		t.Fatal("read-only device destination accepted")
	}
	set(m.mkeys[key>>8], "mkc", "lw", 1)

	// Exercise a real posted DPA receive and owned DUMEM completion queue.
	thread := hwsRequest(uid, dpa.ThreadObject, 0, 144)
	binary.BigEndian.PutUint32(thread[32:], pid)
	binary.BigEndian.PutUint64(thread[40:], 0x40000000)
	binary.BigEndian.PutUint64(thread[72:], base)
	tid := mustCommand(t, m, dpa.CreateObject, thread)
	uar := hwsRequest(uid, dpa.UARObject, 0, 80)
	binary.BigEndian.PutUint32(uar[36:], pid)
	uarID := mustCommand(t, m, dpa.CreateObject, uar)
	cqInput := steeringRequest(uid, 272)
	cqInput[16] = 3
	binary.BigEndian.PutUint32(cqInput[20:], dumem)
	set(cqInput[16:80], "cqc", "uar_page", uint64(uarID))
	binary.BigEndian.PutUint32(cqInput[36:], tid)
	binary.BigEndian.PutUint64(cqInput[72:], 512)
	binary.BigEndian.PutUint64(cqInput[80:], 1024)
	cqInput[92] = 0x80
	cqn := mustCommand(t, m, 0x400, cqInput)

	duplex := func(uar, cq, mid uint32, offset, db uint64) []byte {
		in := steeringRequest(uid, 272)
		binary.BigEndian.PutUint32(in[28:], pd)
		in[33] = 2 << 3
		in[34] = 2 << 3
		binary.BigEndian.PutUint32(in[36:], uar)
		binary.BigEndian.PutUint32(in[148:], cq)
		binary.BigEndian.PutUint32(in[180:], cq)
		binary.BigEndian.PutUint64(in[184:], db)
		in[232] = 0x10
		binary.BigEndian.PutUint32(in[252:], mid)
		binary.BigEndian.PutUint64(in[256:], offset)
		binary.BigEndian.PutUint32(in[264:], mid)
		in[268] = 0x80
		return in
	}
	beforeQPs := len(m.rdmaQPs)
	invalidDuplex := duplex(uarID, cqn, dumem, 128, 768)
	binary.BigEndian.PutUint32(invalidDuplex[148:], 1) // Mixed host/device CQs.
	ownerStatus(t, m, 0x500, invalidDuplex, 16, 5)
	invalidDuplex = duplex(uarID, cqn, dumem, size-64, 768)
	ownerStatus(t, m, 0x500, invalidDuplex, 16, 3)
	if len(m.rdmaQPs) != beforeQPs {
		t.Fatal("failed duplex create published QP")
	}
	deviceQP := mustCommand(t, m, 0x500, duplex(uarID, cqn, dumem, 128, 768))
	hostQP := mustCommand(t, m, 0x500, duplex(hostUAR, 1, hostMID, 0, 2048))
	q := m.rdmaQPs[deviceQP]
	peer := m.rdmaQPs[hostQP]

	for op := uint16(0x502); op <= 0x504; op++ {
		for _, pair := range [][2]uint32{{deviceQP, hostQP}, {hostQP, deviceQP}} {
			transition := steeringRequest(uid, 464)
			binary.BigEndian.PutUint32(transition[8:], pair[0])
			switch op {
			case 0x502:
				transition[26] = 0x18
			case 0x503:
				transition[32] = 0x1e
				binary.BigEndian.PutUint32(transition[44:], pair[1])
				transition[48] = 0x80
			case 0x504:
				transition[56] = 0xa0
				transition[138] = 0xe0
			}
			ownerStatus(t, m, op, transition, 16, 0)
		}
	}

	request := dpa.PCCCreate{Owner: uid, CommandQP: hostQP, CQs: []uint32{cqn}}
	graph, err := m.resolvePCCResources(request)
	if err != nil || graph.process != m.dpaProcessIDs[pid] || graph.host != peer || graph.device != q || graph.workers[cqn] != m.cqs[cqn] {
		t.Fatal("PCC graph", graph, err)
	}
	for _, bad := range []dpa.PCCCreate{
		{Owner: uid, CommandQP: deviceQP, CQs: []uint32{cqn}},
		{Owner: uid, CommandQP: hostQP, CQs: []uint32{1}},
		{Owner: uid, CommandQP: hostQP},
		{Owner: uid + 1, CommandQP: hostQP, CQs: []uint32{cqn}},
	} {
		if _, err := m.resolvePCCResources(bad); err == nil {
			t.Fatal("invalid PCC dependency graph accepted", bad)
		}
	}
	weighted := request
	weighted.CQs = []uint32{cqn, cqn, cqn}
	weightedGraph, err := m.resolvePCCResources(weighted)
	if err != nil || len(weightedGraph.workers) != 1 || len(weightedGraph.workerOrder) != 3 {
		t.Fatal("CQ indirection table", weightedGraph, err)
	}
	// The public host's zero-queue command identity is a resource dependency,
	// not an invented host WQ. Create and transition the real mailbox form.
	endpointCreate := steeringRequest(uid, 464)
	endpointCreate[26], endpointCreate[34], endpointCreate[196], endpointCreate[232], endpointCreate[268] = 0x18, 0x80, 3, 0x10, 0x80
	binary.BigEndian.PutUint32(endpointCreate[28:], pd)
	binary.BigEndian.PutUint32(endpointCreate[36:], hostUAR)
	binary.BigEndian.PutUint32(endpointCreate[252:], hostMID)
	binary.BigEndian.PutUint32(endpointCreate[264:], hostMID)
	endpointID := mustCommand(t, m, 0x500, endpointCreate)
	for op := uint16(0x502); op <= 0x504; op++ {
		tr := steeringRequest(uid, 464)
		binary.BigEndian.PutUint32(tr[8:], endpointID)
		switch op {
		case 0x502:
			tr[26], tr[85] = 0x18, 1
		case 0x503:
			tr[32], tr[48], tr[85] = 0x7e, 0x80, 1
			binary.BigEndian.PutUint32(tr[44:], deviceQP)
		case 0x504:
			tr[56], tr[137], tr[138] = 0x70, 7, 0x20
		}
		ownerStatus(t, m, op, tr, 16, 0)
	}
	q.localPeer = endpointID
	endpointRequest := weighted
	endpointRequest.CommandQP = endpointID
	endpointGraph, err := m.resolvePCCResources(endpointRequest)
	if err != nil || endpointGraph.host != m.rdmaQPs[endpointID] || len(endpointGraph.queues) != 1 {
		t.Fatal("endpoint graph", endpointGraph, err)
	}
	q.localPeer = hostQP
	endpointDelete := steeringRequest(uid, 16)
	binary.BigEndian.PutUint32(endpointDelete[8:], endpointID)
	ownerStatus(t, m, 0x501, endpointDelete, 16, 0)
	q.retired = true
	if _, err := m.resolvePCCResources(request); err == nil {
		t.Fatal("retired command peer accepted")
	}
	q.retired = false
	stagedCreate := hwsRequest(uid, dpa.PCCConfigObject, 0, 560)
	binary.BigEndian.PutUint32(stagedCreate[24:], hostQP)
	stagedCreate[24], stagedCreate[28] = 3, 1
	binary.BigEndian.PutUint32(stagedCreate[48:], cqn)
	configID := mustCommand(t, m, dpa.CreateObject, stagedCreate)
	config := m.pccConfigs[configID]
	if config == nil || !config.slots.Snapshot()[0].Present || !m.pccQPInUse(peer) || !m.pccCQInUse(cqn, m.cqs[cqn]) {
		t.Fatal("staged PCC configuration lost dependencies")
	}
	stagedModify := hwsRequest(uid, dpa.PCCConfigObject, configID, 560)
	binary.BigEndian.PutUint64(stagedModify[16:], 3)
	stagedModify[24], stagedModify[30] = 3, 1
	ownerStatus(t, m, 0xa01, stagedModify, 16, 0)
	beforeSlots := config.slots.Snapshot()
	if !beforeSlots[0].Present || !beforeSlots[1].Present {
		t.Fatal("PCC modify overwrote earlier slot")
	}
	stagedModify[24], stagedModify[30] = 0, 2
	ownerStatus(t, m, 0xa01, stagedModify, 16, 2)
	if config.slots.Snapshot() != beforeSlots {
		t.Fatal("unsupported activation mutated staged configuration")
	}
	ownerStatus(t, m, dpa.QueryObject, hwsRequest(uid, dpa.PCCConfigObject, configID, 16), 560, 2)
	for _, qpID := range []uint32{hostQP, deviceQP} {
		destroy := steeringRequest(uid, 16)
		binary.BigEndian.PutUint32(destroy[8:], qpID)
		ownerStatus(t, m, 0x501, destroy, 16, 6)
	}
	cqDelete := steeringRequest(uid, 16)
	binary.BigEndian.PutUint32(cqDelete[8:], cqn)
	ownerStatus(t, m, 0x401, cqDelete, 16, 6)
	ownerStatus(t, m, dpa.DestroyObject, hwsRequest(uid, dpa.PCCConfigObject, configID, 16), 16, 0)
	if m.pccConfigs[configID] != nil || m.pccQPInUse(peer) || m.pccCQInUse(cqn, m.cqs[cqn]) {
		t.Fatal("PCC destroy retained staged dependency pins")
	}
	outboxInput := hwsRequest(uid, dpa.OutboxObject, 0, 80)
	binary.BigEndian.PutUint32(outboxInput[32:], pid)
	binary.BigEndian.PutUint32(outboxInput[36:], uarID)
	binary.BigEndian.PutUint32(outboxInput[40:], 7)
	outboxID := mustCommand(t, m, dpa.CreateObject, outboxInput)

	duplicate := mustCommand(t, m, dpa.CreateObject, outboxInput)
	if _, _, err := m.installPCCBinding(request); err != dpa.ErrBusy {
		t.Fatal("ambiguous PCC outboxes accepted", err)
	}
	if m.dpaOutboxes[outboxID].pcc != nil || m.dpaOutboxes[duplicate].pcc != nil {
		t.Fatal("failed binding published")
	}
	ownerStatus(t, m, dpa.DestroyObject, hwsRequest(uid, dpa.OutboxObject, duplicate, 16), 16, 0)
	existingNetwork := &rdmaQP{state: 3}
	m.rdmaQPs[0xf00000] = existingNetwork
	activation := append([]byte(nil), stagedCreate...)
	activation[24] = 0
	activationOp := dpa.CreateObject
	var activeID uint32
	if staged {
		activeID = mustCommand(t, m, dpa.CreateObject, stagedCreate)
		activation = hwsRequest(uid, dpa.PCCConfigObject, activeID, 560)
		binary.BigEndian.PutUint64(activation[16:], 3)
		activationOp = 0xa01
		// Activation must use the final MODIFY options, not the original CREATE.
		binary.BigEndian.PutUint64(activation[32:], 1<<52)
	}
	ownerStatus(t, m, activationOp, activation, 16, 6)
	if m.dpaOutboxes[outboxID].pcc != nil || existingNetwork.pacer != nil {
		t.Fatal("unstarted worker activated")
	}
	start := hwsRequest(uid, dpa.ThreadObject, tid, 144)
	binary.BigEndian.PutUint64(start[16:], 3)
	binary.BigEndian.PutUint32(start[56:], 0x100)
	ownerStatus(t, m, 0xa01, start, 16, 0)
	if err := m.notifyDPAThread(uid, tid); err != nil {
		t.Fatal(err)
	}
	if err := m.HandleEvents(); err != nil {
		t.Fatal(err)
	}
	armBackend := &dpaSendOutbox{model: m, owner: uid, process: m.dpaProcessIDs[pid], configuration: outboxID, uar: uarID}
	if err := armBackend.ArmCQ(cqn, 0); err != nil {
		t.Fatal(err)
	}
	if err := m.HandleEvents(); err != nil {
		t.Fatal(err)
	}
	activated := ownerStatus(t, m, activationOp, activation, 16, 0)
	if !staged {
		activeID = binary.BigEndian.Uint32(activated[8:])
	}
	binding := m.dpaOutboxes[outboxID].pcc
	if binding == nil || !binding.tableProvisioned || binding.dependencies == nil || m.pccConfigs[activeID].binding != binding {
		t.Fatal("guest activation missing binding")
	}
	if binding.priorityEnabled != staged {
		t.Fatal("final PCC option not applied")
	}
	query := hwsRequest(uid, dpa.PCCConfigObject, activeID, 16)
	ownerStatus(t, m, dpa.QueryObject, query, 16, 0x51)
	statusReply := ownerStatus(t, m, dpa.QueryObject, query, 560, 0)
	if statusReply[24] != byte(dpa.PCCActive) {
		t.Fatal("active runtime query", statusReply[24])
	}
	m.cqs[cqn].dpaThread = 0
	statusReply = ownerStatus(t, m, dpa.QueryObject, query, 560, 0)
	if statusReply[24] != byte(dpa.PCCError) {
		t.Fatal("broken worker reported active")
	}
	m.cqs[cqn].dpaThread = tid

	if existingNetwork.pacer == nil || existingNetwork.pccTX == nil || existingNetwork.pccTX.cqn != cqn || binding.flows[0xf00000] != existingNetwork {
		t.Fatal("existing RTS flow did not join PCC")
	}
	newNetwork := &rdmaQP{state: 2, pacer: existingNetwork.pacer}
	m.rdmaQPs[0xf00001] = newNetwork
	networkRTS := steeringRequest(uid, 256)
	binary.BigEndian.PutUint32(networkRTS[8:], 0xf00001)
	qpSet(networkRTS[24:], 0x3c8, 24, 123)
	priorContext := newNetwork.context
	ownerStatus(t, m, 0x504, networkRTS, 16, 6)
	if newNetwork.state != 2 || newNetwork.context != priorContext || newNetwork.pccTX != nil {
		t.Fatal("failed PCC admission changed QP transition")
	}
	newNetwork.pacer = nil
	ownerStatus(t, m, 0x504, networkRTS, 16, 0)
	if newNetwork.state != 3 || newNetwork.pccTX == nil || newNetwork.pacer == nil || binding.flows[0xf00001] != newNetwork {
		t.Fatal("new RTS flow did not join PCC")
	}
	m.removePCCFlow(0xf00000, existingNetwork)
	m.removePCCFlow(0xf00001, newNetwork)
	delete(m.rdmaQPs, 0xf00000)
	delete(m.rdmaQPs, 0xf00001)
	if _, _, err := m.installPCCBinding(request); err != dpa.ErrBusy || m.dpaOutboxes[outboxID].pcc != binding {
		t.Fatal("existing binding replaced", err)
	}
	for _, id := range []uint32{hostQP, deviceQP} {
		destroy := steeringRequest(uid, 16)
		binary.BigEndian.PutUint32(destroy[8:], id)
		ownerStatus(t, m, 0x501, destroy, 16, 6)
	}
	for _, id := range []uint32{1, cqn} {
		destroy := steeringRequest(uid, 16)
		binary.BigEndian.PutUint32(destroy[8:], id)
		ownerStatus(t, m, 0x401, destroy, 16, 6)
	}
	ownerStatus(t, m, dpa.DestroyObject, hwsRequest(uid, dpa.OutboxObject, outboxID, 16), 16, 6)
	ownerStatus(t, m, dpa.DestroyObject, hwsRequest(uid, dpa.PCCConfigObject, activeID, 16), 16, 0)
	ownerStatus(t, m, dpa.DestroyObject, hwsRequest(uid, dpa.OutboxObject, outboxID, 16), 16, 0)
	if m.pccQPInUse(q) || m.pccQPInUse(peer) || m.pccCQInUse(cqn, m.cqs[cqn]) {
		t.Fatal("closed PCC binding retained pins")
	}

	if q.ring.BaseOffset != 192 || q.localRQ.BaseOffset != 128 || peer.ring.BaseOffset != 64 || peer.localRQ.BaseOffset != 0 {
		t.Fatal("duplex ring partition")
	}
	var descriptor [16]byte
	binary.BigEndian.PutUint32(descriptor[:], 4)
	binary.BigEndian.PutUint32(descriptor[4:], key)
	binary.BigEndian.PutUint64(descriptor[8:], base+32)
	if err := m.dpaProcesses.Write(uid, m.dpaProcessIDs[pid], base+128, descriptor[:]); err != nil {
		t.Fatal(err)
	}
	if err := m.dpaProcesses.Write(uid, m.dpaProcessIDs[pid], base+768, []byte{0, 0, 0, 1}); err != nil {
		t.Fatal(err)
	}
	payload := []byte{11, 12, 13, 14}

	hostAddress := get(m.mkeys[hostKey>>8], "mkc", "start_addr") + 1024
	if err := m.transferOwnedRegisteredMemory(uid, hostKey, hostAddress, payload, true); err != nil {
		t.Fatal(err)
	}
	var sendWQE [64]byte
	sendWQE[3] = 0xa
	sendWQE[11] = 8
	binary.BigEndian.PutUint32(sendWQE[4:], hostQP<<8|2)
	binary.BigEndian.PutUint32(sendWQE[16:], 4)
	binary.BigEndian.PutUint32(sendWQE[20:], hostKey)
	binary.BigEndian.PutUint64(sendWQE[24:], hostAddress)
	if err := peer.ring.Transfer(mem, 0, sendWQE[:], true); err != nil {
		t.Fatal(err)
	}
	hostDB, ok := m.userRing(uid, hostMID, 2048, 0, 3, 1)
	if !ok {
		t.Fatal("host DBR")
	}
	if err := hostDB.Transfer(mem, 4, []byte{0, 0, 0, 1}, true); err != nil {
		t.Fatal(err)
	}
	// Block sender completion after delivery, then retry without another receive.
	hostCQ := m.cqs[1]
	hostCQ.producer = uint32(1) << hostCQ.ring.LogSize

	notifier := &eventCount{}
	m.SetNotifier(notifier)
	var doorbell [8]byte
	binary.BigEndian.PutUint32(doorbell[4:], hostQP<<8|2)
	if err := m.Write(uint64(hostUAR+1)<<12|0x800, binary.LittleEndian.Uint64(doorbell[:]), 8); err != nil {
		t.Fatal(err)
	}
	if notifier.calls.Load() != 0 {
		t.Fatal("foreign UAR woke local QP")
	}
	if err := m.Write(uint64(hostUAR)<<12|0x800, binary.LittleEndian.Uint64(doorbell[:]), 8); err != nil {
		t.Fatal(err)
	}
	if notifier.calls.Load() != 1 {
		t.Fatal("host QP doorbell did not notify")
	}
	m.SetNotifier(nil) // Keep the completion retry deterministic below.
	if err := m.HandleEvents(); err != nil {
		t.Fatal(err)
	}

	if q.localReceive.Consumer() != 1 || peer.localSend.Consumer() != 0 {
		t.Fatal("completion backpressure lost pending send")
	}
	hostCQ.producer = 0
	if err := m.pumpRDMA(); err != nil {
		t.Fatal(err)
	}
	if q.localReceive.Consumer() != 1 || peer.localSend.Consumer() != 1 || hostCQ.producer != 1 {
		t.Fatal("completion retry duplicated delivery")
	}

	if err := m.dpaProcesses.Read(uid, m.dpaProcessIDs[pid], base+32, got); err != nil || !bytes.Equal(got, payload) {
		t.Fatal(got, err)
	}
	var completion [64]byte
	if err := m.dpaProcesses.Read(uid, m.dpaProcessIDs[pid], base+1024, completion[:]); err != nil {
		t.Fatal(err)
	}
	if binary.BigEndian.Uint32(completion[44:]) != 4 || binary.BigEndian.Uint32(completion[56:]) != deviceQP || completion[63] != 0x20 || q.localReceive.Consumer() != 1 {
		t.Fatalf("receive completion %x", completion)
	}
	if err := m.deliverLocalReceive(uid, deviceQP, hostQP, payload); err == nil {
		t.Fatal("reused consumed receive")
	}
	m.rdmaQPs[hostQP].retired = true
	if err := m.deliverLocalReceive(uid, deviceQP, hostQP, payload); err == nil {
		t.Fatal("retired sender accepted")
	}
	delete(m.rdmaQPs, deviceQP)
	delete(m.rdmaQPs, hostQP)
	cqDestroy := steeringRequest(uid, 16)
	binary.BigEndian.PutUint32(cqDestroy[8:], cqn)
	// Consume the completion before destroying its queue.
	if err := m.dpaProcesses.Write(uid, m.dpaProcessIDs[pid], base+512, []byte{0, 0, 0, 1}); err != nil {
		t.Fatal(err)
	}
	ownerStatus(t, m, 0x401, cqDestroy, 16, 0)
	ownerStatus(t, m, dpa.DestroyObject, hwsRequest(uid, dpa.ThreadObject, tid, 16), 16, 0)
	ownerStatus(t, m, dpa.DestroyObject, hwsRequest(uid, dpa.UARObject, uarID, 16), 16, 0)
	if m.keyAllows(key, pd, true) {
		t.Fatal("device key accepted by physical DMA backend")
	}
	for _, tc := range []struct {
		uid     uint16
		key, pd uint32
		address uint64
	}{{uid, key ^ 1, pd, base}, {uid, key, pd + 1, base}, {uid, key, pd, base + size - 2}, {uid, key, pd, base - 1}, {uid, key, pd, ^uint64(0)}} {
		if err := m.transferDeviceKey(tc.uid, tc.key, tc.pd, tc.address, data, true); err == nil {
			t.Fatalf("accepted %+v", tc)
		}
	}
	other := steeringUID(t, m)
	if err := m.transferDeviceKey(other, key, pd, base, data, true); err == nil {
		t.Fatal("foreign owner")
	}
	set(m.mkeys[keyID], "mkc", "lw", 0)
	if err := m.transferDeviceKey(uid, key, pd, base, data, true); err == nil {
		t.Fatal("read-only key writable")
	}
	set(m.mkeys[keyID], "mkc", "lw", 1)
	for _, field := range []string{"access_mode_1_0", "rw"} {
		invalid := bytes.Clone(create)
		set(invalid[16:80], "mkc", field, 1)
		ownerStatus(t, m, 0x200, invalid, 16, 3)
	}
	wrong := bytes.Clone(create)
	binary.BigEndian.PutUint32(wrong[100:], dumem+1)
	ownerStatus(t, m, 0x200, wrong, 16, 3)
	wrong = bytes.Clone(create)
	binary.BigEndian.PutUint64(wrong[104:], size-1)
	ownerStatus(t, m, 0x200, wrong, 16, 3)
	ownerStatus(t, m, dpa.DestroyObject, hwsRequest(uid, dpa.MemoryObject, aid, 16), 16, 0)
	if _, _, err := m.deviceKeyRange(uid, key, pd, base, 4, true); err == nil {
		t.Fatal("freed allocation passed preflight")
	}
	if err := m.transferDeviceKey(uid, key, pd, base, data, true); err == nil {
		t.Fatal("freed allocation writable")
	}
	ownerStatus(t, m, dpa.DestroyObject, hwsRequest(uid, dpa.ProcessObject, pid, 16), 16, 0)
	if err := m.transferDeviceKey(uid, key, pd, base, data, true); err == nil {
		t.Fatal("destroyed process writable")
	}
	destroy := steeringRequest(uid, 16)
	binary.BigEndian.PutUint32(destroy[8:], keyID)
	ownerStatus(t, m, 0x202, destroy, 16, 0)
	if m.registeredKeys[keyID] != nil {
		t.Fatal("key leaked")
	}
}
