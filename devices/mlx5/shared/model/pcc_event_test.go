// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"context"
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/roce"
	"testing"
	"time"
)

func TestPCCEventCQPublicationAndWake(t *testing.T) {
	m, mem, uid, _, _, key, _, _ := counterASOFixture(t)
	raw := mailboxDPAImage()
	instructions := []uint32{0x00000513, 0x00000893, 0x00000073}
	binary.LittleEndian.PutUint64(raw[96:], 12)
	binary.LittleEndian.PutUint64(raw[104:], 32)
	for i, ins := range instructions {
		binary.LittleEndian.PutUint32(raw[128+i*4:], ins)
	}
	if err := mem.Write(0x60000, raw); err != nil {
		t.Fatal(err)
	}
	create := hwsRequest(uid, dpa.ProcessObject, 0, 272)
	binary.BigEndian.PutUint32(create[32:], key)
	binary.BigEndian.PutUint32(create[36:], uint32(len(raw)))
	binary.BigEndian.PutUint64(create[40:], 0x100000000)
	pid := mustCommand(t, m, dpa.CreateObject, create)
	process := m.dpaProcessIDs[pid]
	allocation := hwsRequest(uid, dpa.MemoryObject, 0, 80)
	binary.BigEndian.PutUint32(allocation[32:], pid)
	mid := mustCommand(t, m, dpa.CreateObject, allocation)
	reply := ownerStatus(t, m, dpa.QueryObject, hwsRequest(uid, dpa.MemoryObject, mid, 16), 80, 0)
	address := binary.BigEndian.Uint64(reply[40:])
	thread := hwsRequest(uid, dpa.ThreadObject, 0, 144)
	binary.BigEndian.PutUint32(thread[32:], pid)
	binary.BigEndian.PutUint64(thread[40:], 0x40000000)
	binary.BigEndian.PutUint64(thread[72:], address)
	tid := mustCommand(t, m, dpa.CreateObject, thread)
	start := hwsRequest(uid, dpa.ThreadObject, tid, 144)
	binary.BigEndian.PutUint64(start[16:], 3)
	binary.BigEndian.PutUint32(start[56:], 0x100)
	ownerStatus(t, m, 0xa01, start, 16, 0)
	if err := m.HandleEvents(); err != nil {
		t.Fatal(err)
	}
	state := m.dpaThreads[tid].state
	before := state.Retired
	dumem, base, _, err := m.dpaProcesses.DUMEM(uid, process)
	if err != nil {
		t.Fatal(err)
	}
	uar := hwsRequest(uid, dpa.UARObject, 0, 80)
	binary.BigEndian.PutUint32(uar[36:], pid)
	uarID := mustCommand(t, m, dpa.CreateObject, uar)
	cqCreate := steeringRequest(uid, 272)
	cqCreate[16] = 3
	set(cqCreate[16:80], "cqc", "st", 9)
	binary.BigEndian.PutUint32(cqCreate[20:], dumem)
	set(cqCreate[16:80], "cqc", "uar_page", uint64(uarID))
	binary.BigEndian.PutUint32(cqCreate[36:], tid)
	binary.BigEndian.PutUint64(cqCreate[72:], address-base+512)
	binary.BigEndian.PutUint64(cqCreate[80:], address-base+1024)
	cqCreate[92] = 0x80
	cqn := mustCommand(t, m, 0x400, cqCreate)
	outbox := hwsRequest(uid, dpa.OutboxObject, 0, 80)
	binary.BigEndian.PutUint32(outbox[32:], pid)
	binary.BigEndian.PutUint32(outbox[36:], uarID)
	binary.BigEndian.PutUint32(outbox[40:], 7)
	oid := mustCommand(t, m, dpa.CreateObject, outbox)
	rates, err := newPCCRateBinding(uid, process, 4)
	if err != nil {
		t.Fatal(err)
	}
	resource := m.dpaOutboxes[oid]
	resource.pcc = rates
	m.dpaOutboxes[oid] = resource
	q := &rdmaQP{state: 3}
	m.rdmaQPs[23] = q
	// Failed admission must not consume the bounded worker table or leave a
	// pacer on a QP that has no usable event route.
	for i := 0; i < 300; i++ {
		if err := rates.bindRoutedFlow(m, oid, cqn+1, 23, 0, 0, 0); err != dpa.ErrPermission {
			t.Fatal("failed route admission", i, err)
		}
		if q.pacer != nil || q.pccTX != nil || len(rates.flows) != 0 || len(rates.pacers) != 0 || len(rates.flowTags) != 0 {
			t.Fatal("failed admission retained flow state", i)
		}
	}
	if err := rates.bindFlow(m, 23, 300_000_000_000); err != nil {
		t.Fatal(err)
	}
	event := dpa.PCCEvent{QPN: 23, Type: 3, FlowTag: 1, Sequence: 2, Timestamp: 1000}
	// A configured thread that has never started cannot consume PCC events.
	unstarted := mustCommand(t, m, dpa.CreateObject, thread)
	m.cqs[cqn].dpaThread = unstarted
	if err := rates.publishEvent(m, oid, cqn, 9, event); err != dpa.ErrClosed || rates.events.Pending() != 0 || m.cqs[cqn].producer != 0 {
		t.Fatal("unstarted worker accepted event", err)
	}
	m.cqs[cqn].dpaThread = tid
	ownerStatus(t, m, dpa.DestroyObject, hwsRequest(uid, dpa.ThreadObject, unstarted, 16), 16, 0)
	if err := m.pccWorkerReady(uid, process, m.cqs[cqn], false); err != nil {
		t.Fatal("waiting worker rejected", err)
	}
	if err := m.pccWorkerReady(uid, process, m.cqs[cqn], true); err != nil {
		t.Fatal("armed running worker rejected", err)
	}
	if err := rates.publishEvent(m, oid, cqn, 9, event); err != nil {
		t.Fatal(err)
	}
	if err := m.pccWorkerReady(uid, process, m.cqs[cqn], true); err != dpa.ErrBusy {
		t.Fatal("disarmed queue accepted for activation", err)
	}
	if err := m.pccWorkerReady(uid, process, m.cqs[cqn], false); err != nil {
		t.Fatal("notified worker rejected during event processing", err)
	}
	if state.Retired != before || rates.events.Pending() != 1 || m.cqs[cqn].producer != 1 {
		t.Fatal("publication executed inline or lost event")
	}
	var actual [64]byte
	if err := m.dpaProcesses.Read(uid, process, address+1024, actual[:]); err != nil {
		t.Fatal(err)
	}
	if binary.BigEndian.Uint16(actual[:]) != 9 || binary.BigEndian.Uint32(actual[8:]) != 23 || binary.BigEndian.Uint32(actual[12:]) != 3 || actual[63]&1 != 0 {
		t.Fatalf("wrong CQ payload %x", actual)
	}
	if err := rates.publishEvent(m, oid, cqn, 10, event); err != dpa.ErrBusy || rates.events.Pending() != 1 {
		t.Fatal("full CQ reserved another token", err)
	}
	if err := m.HandleEvents(); err != nil {
		t.Fatal(err)
	}
	if state.Retired != before+3 {
		t.Fatal("worker did not wake", state.Retired, before)
	}
	backend := &dpaSendOutbox{model: m, owner: uid, process: process, configuration: oid, uar: uarID}
	if err := backend.ApplyCongestionUpdate(dpa.CongestionUpdate{Token: 9, ReciprocalRate: 4096}); err != nil {
		t.Fatal(err)
	}
	var consumer [4]byte
	binary.BigEndian.PutUint32(consumer[:], 1)
	if err := m.dpaProcesses.Write(uid, process, address+512, consumer[:]); err != nil {
		t.Fatal(err)
	}
	rates.dependencies = &pccResources{workers: make(map[uint32]*completionQueue)}
	producer := m.cqs[cqn].producer
	if err := rates.routeTX(m, oid, cqn, 23, 0, 0, 0); err != dpa.ErrPermission || q.pccTX != nil {
		t.Fatal("unlisted worker CQ acquired route", err)
	}
	if err := rates.publishEvent(m, oid, cqn, 10, event); err != dpa.ErrPermission || rates.events.Pending() != 0 || m.cqs[cqn].producer != producer {
		t.Fatal("unlisted worker CQ received event", err)
	}
	// A reused numeric CQ handle must not satisfy the captured dependency.
	rates.dependencies.workers[cqn] = new(completionQueue)
	if err := rates.routeTX(m, oid, cqn, 23, 0, 0, 0); err != dpa.ErrPermission {
		t.Fatal("replacement worker CQ acquired route", err)
	}
	rates.dependencies.workers[cqn] = m.cqs[cqn]
	second := &rdmaQP{state: 3}
	m.rdmaQPs[24] = second
	if err := rates.bindRoutedFlow(m, oid, cqn, 24, 0, 0, 0); err != nil || second.pacer == nil || second.pccTX == nil {
		t.Fatal("combined flow admission", err)
	}
	installed := second.pccTX
	if err := rates.bindRoutedFlow(m, oid, cqn, 24, 0, 0, 0); err != dpa.ErrPermission || second.pccTX != installed || second.pacer != rates.pacers[24] {
		t.Fatal("repeat admission damaged existing flow", err)
	}
	m.removePCCFlow(24, second)
	delete(m.rdmaQPs, 24)
	if err := rates.routeTX(m, oid, cqn, 23, 0, 0, 0); err != nil {
		t.Fatal(err)
	}
	// Routing pins the CQ even before the first generated event.
	cqDestroy := steeringRequest(uid, 16)
	binary.BigEndian.PutUint32(cqDestroy[8:], cqn)
	ownerStatus(t, m, 0x401, cqDestroy, 16, 6)
	if m.cqs[cqn] == nil {
		t.Fatal("routed CQ destroyed")
	}
	link := &testLink{blocked: true}
	m.link = link
	now := time.Unix(100, 0)
	probeID, err := rates.probes.Reserve(uint64(rates.flowTags[23]), now)
	if err != nil {
		t.Fatal(err)
	}

	// Exercise nanosecond precision beyond the 32-bit timestamp wrap.
	m.started = now.Add(-time.Duration(uint64(1) << 32))
	dataPacket := roce.Packet{Opcode: roce.WriteOnly, QPN: 23, AckRequest: true, Length: 928, Payload: make([]byte, 928)}
	frame, err := roce.Encode(dataPacket)
	if err != nil {
		t.Fatal(err)
	}
	if m.transmitRDMAFrame(q, now, frame) || q.pccTX.sequence != 0 || rates.events.Pending() != 0 {
		t.Fatal("rejected packet created event")
	}
	link.blocked = false
	if !m.transmitRDMAFrame(q, now, frame) || q.pccTX.pending != nil || m.cqs[cqn].producer != 2 {
		t.Fatal("accepted packet event missing")
	}
	if err := m.dpaProcesses.Read(uid, process, address+1024, actual[:]); err != nil {
		t.Fatal(err)
	}
	if binary.BigEndian.Uint32(actual[16:]) != rates.flowTags[23] || binary.BigEndian.Uint32(actual[20:]) != 1 || binary.BigEndian.Uint32(actual[32:]) != 0x10020 {
		t.Fatalf("TX counters %x", actual)
	}
	if binary.BigEndian.Uint32(actual[12:]) != 1<<24|3 {
		t.Fatalf("accepted ACK-requesting packet lost ACK_EXPECTED: %x", actual)
	}
	dataPacket.AckRequest = false
	frame, err = roce.Encode(dataPacket)
	if err != nil {
		t.Fatal(err)
	}
	firstToken := binary.BigEndian.Uint16(actual[:])
	if !m.transmitRDMAFrame(q, now.Add(time.Millisecond+123*time.Nanosecond), frame) || q.pccTX.pending == nil || len(link.tx) != 2 {
		t.Fatal("full CQ lost accepted event")
	}
	if m.transmitRDMAFrame(q, now.Add(2*time.Millisecond), frame) || len(link.tx) != 2 || q.pccTX.sequence != 2 {
		t.Fatal("pending event did not bound sends")
	}
	if err := backend.ApplyCongestionUpdate(dpa.CongestionUpdate{Token: firstToken, ReciprocalRate: 4096}); err != nil {
		t.Fatal(err)
	}
	binary.BigEndian.PutUint32(consumer[:], 2)
	if err := m.dpaProcesses.Write(uid, process, address+512, consumer[:]); err != nil {
		t.Fatal(err)
	}
	if err := q.pccTX.flush(m); err != nil || q.pccTX.pending != nil || len(link.tx) != 2 || m.cqs[cqn].producer != 3 {
		t.Fatal("event retry retransmitted packet", err)
	}
	if err := m.dpaProcesses.Read(uid, process, address+1024, actual[:]); err != nil {
		t.Fatal(err)
	}
	if binary.BigEndian.Uint32(actual[12:]) != 3 || binary.BigEndian.Uint32(actual[20:]) != 2 || binary.BigEndian.Uint32(actual[24:]) != 1000123 || binary.BigEndian.Uint32(actual[28:]) != 1000123 {
		t.Fatal("pending event lost original timestamp/sequence")
	}

	// A received CNP waits behind the published TX event and must not emit an
	// RC ACK or consume send state. Peer validation applies before event creation.
	peer := [6]byte{2, 3, 4, 5, 6, 7}
	copy(q.context[62:68], peer[:])
	packet := roce.Packet{Opcode: roce.CNP, QPN: 23, DestinationMAC: m.port.mac}
	bad, err := roce.Encode(packet)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.receiveRDMAAt(bad, now.Add(2*time.Millisecond)); err != nil || q.pccTX.sequence != 2 {
		t.Fatal("foreign CNP admitted", err)
	}
	packet.SourceMAC = peer
	cnp, err := roce.Encode(packet)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 64; i++ {
		if err := m.receiveRDMAAt(cnp, now.Add(time.Duration(i+2)*time.Millisecond+789*time.Nanosecond)); err != nil {
			t.Fatal(err)
		}
	}
	if q.pccTX.sequence != 66 || len(link.tx) != 2 || q.pccTX.pending.Type != 2 {
		t.Fatal("CNP altered RC transport or lost events")
	}
	if err := m.receiveRDMAAt(cnp, now); err != dpa.ErrLimit || q.pccTX.sequence != 66 {
		t.Fatal("unbounded CNP queue", err)
	}
	token := binary.BigEndian.Uint16(actual[:])
	if err := backend.ApplyCongestionUpdate(dpa.CongestionUpdate{Token: token, ReciprocalRate: 4096}); err != nil {
		t.Fatal(err)
	}
	binary.BigEndian.PutUint32(consumer[:], 3)
	if err := m.dpaProcesses.Write(uid, process, address+512, consumer[:]); err != nil {
		t.Fatal(err)
	}
	if err := q.pccTX.flush(m); err != dpa.ErrBusy {
		t.Fatal("expected next CNP retained", err)
	}
	if err := m.dpaProcesses.Read(uid, process, address+1024, actual[:]); err != nil {
		t.Fatal(err)
	}
	if binary.BigEndian.Uint32(actual[12:]) != 2 || binary.BigEndian.Uint32(actual[20:]) != 3 || binary.BigEndian.Uint32(actual[24:]) != 2000789 || binary.BigEndian.Uint32(actual[28:]) != 2000789 || binary.BigEndian.Uint32(actual[32:]) != 3 || binary.BigEndian.Uint32(actual[36:]) != 1 {
		t.Fatalf("CNP event %x", actual)
	}
	// Retain a fixture measurement behind the queued CNP events. Retry via
	// the device pump must preserve the measurement and publish exactly once.
	if err := rates.probes.MarkSent(probeID, now, 0xfffffff0); err != nil {
		t.Fatal(err)
	}
	if err := rates.probes.Complete(probeID, now.Add(time.Millisecond), 84, 8, 16, func(result dpa.PCCProbeResult) error {
		return rates.publishProbe(m, result)
	}); err != dpa.ErrBusy || q.pccTX.sequence != 66 {
		t.Fatal("RTT bypassed queued events or consumed sequence", err)
	}
	for i := 0; i < 64; i++ {
		if err := m.dpaProcesses.Read(uid, process, address+1024, actual[:]); err != nil {
			t.Fatal(err)
		}
		if err := backend.ApplyCongestionUpdate(dpa.CongestionUpdate{Token: binary.BigEndian.Uint16(actual[:]), ReciprocalRate: 4096}); err != nil {
			t.Fatal(err)
		}
		binary.BigEndian.PutUint32(consumer[:], m.cqs[cqn].producer)
		if err := m.dpaProcesses.Write(uid, process, address+512, consumer[:]); err != nil {
			t.Fatal(err)
		}
		if err := q.pccTX.flush(m); err != nil && err != dpa.ErrBusy {
			t.Fatal(err)
		}
	}
	if q.pccTX.pending != nil || rates.events.Pending() != 0 {
		t.Fatal("CNP drain incomplete")
	}
	// A stale generation cannot target the live QP, even with valid times.
	if err := rates.publishProbe(m, dpa.PCCProbeResult{Flow: uint64(rates.flowTags[23]) + 8192}); err != dpa.ErrPermission {
		t.Fatal("stale flow received RTT", err)
	}
	beforeRTT := m.cqs[cqn].producer
	if err := m.pumpRDMAAt(now.Add(2 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if rates.probes.Pending() != 0 || m.cqs[cqn].producer != beforeRTT+1 || q.pccTX.sequence != 67 || len(link.tx) != 2 {
		t.Fatal("RTT retry lost result, sequence, or retransmitted a packet")
	}
	if err := m.dpaProcesses.Read(uid, process, address+1024, actual[:]); err != nil {
		t.Fatal(err)
	}
	if binary.BigEndian.Uint32(actual[12:]) != 6 || binary.BigEndian.Uint32(actual[16:]) != rates.flowTags[23] || binary.BigEndian.Uint32(actual[20:]) != 67 || binary.BigEndian.Uint32(actual[24:]) != 84 || binary.BigEndian.Uint32(actual[28:]) != 0xfffffff0 || binary.BigEndian.Uint32(actual[32:]) != 8 || binary.BigEndian.Uint32(actual[36:]) != 16 || binary.BigEndian.Uint32(actual[40:]) != 0 {
		t.Fatalf("RTT event lost original nanosecond words: %x", actual)
	}
	if err := m.pumpRDMAAt(now.Add(3 * time.Second)); err != nil || m.cqs[cqn].producer != beforeRTT+1 {
		t.Fatal("RTT retry published twice", err)
	}
	// Probe + rate updates commit together against a real published token.
	probeToken := binary.BigEndian.Uint16(actual[:])
	beforeRate, err := q.pacer.Interval(1500)
	if err != nil {
		t.Fatal(err)
	}
	if err := backend.ApplyCongestionUpdate(dpa.CongestionUpdate{Token: probeToken, Probe: true}); err != dpa.ErrRange || rates.probes.Pending() != 0 || rates.events.Pending() != 1 {
		t.Fatal("zero rate partially committed", err)
	}
	if err := backend.ApplyCongestionUpdate(dpa.CongestionUpdate{Token: probeToken, Probe: true, ProbeSlot: 1, ReciprocalRate: 8192}); err != dpa.ErrPermission || rates.probes.Pending() != 0 || rates.events.Pending() != 1 {
		t.Fatal("unsupported slot partially committed", err)
	}
	if err := backend.ApplyCongestionUpdate(dpa.CongestionUpdate{Token: probeToken, Probe: true, ReciprocalRate: 8192}); err != dpa.ErrRange || rates.probes.Pending() != 0 || rates.events.Pending() != 1 {
		t.Fatal("invalid path partially committed", err)
	}
	if after, err := q.pacer.Interval(1500); err != nil || after != beforeRate {
		t.Fatal("rejected update changed rate", after, err)
	}
	copy(m.roceAddresses[0][12:16], []byte{192, 0, 2, 1})
	m.roceAddresses[0][27] = 2
	copy(q.context[52:56], []byte{192, 0, 2, 2})
	// Select the configured UAR and execute the actual interpreted CC MMIO
	// store. This also catches accidental runtime-lock reentry in queueProbe.
	code := make([]byte, 8)
	binary.LittleEndian.PutUint32(code, 0x73)
	binary.LittleEndian.PutUint32(code[4:], 0x00b63023)
	if err := m.dpaProcesses.Map(uid, process, 0x93000000, 8, dpa.Executable, code); err != nil {
		t.Fatal(err)
	}
	if err := m.dpaProcesses.SetDefaultOutbox(uid, process, uint16(oid)); err != nil {
		t.Fatal(err)
	}
	mmio := &dpa.Thread{PC: 0x93000000}
	mmio.X[17] = 5
	if err := m.dpaProcesses.Run(context.Background(), uid, process, mmio, 1); err != nil {
		t.Fatal(err)
	}
	mmio.X[11], mmio.X[12] = uint64(probeToken)<<48|1<<32|8192, 0x200000340
	if err := m.dpaProcesses.Run(context.Background(), uid, process, mmio, 1); err != nil || rates.probeWire.Pending() != 1 || rates.events.Pending() != 0 || len(link.tx) != 2 {
		t.Fatal("probe MMIO was not queued atomically", err)
	}
	if after, err := q.pacer.Interval(1500); err != nil || after != beforeRate*2 {
		t.Fatal("probe rate update missing", after, err)
	}
	binary.BigEndian.PutUint32(consumer[:], m.cqs[cqn].producer)
	if err := m.dpaProcesses.Write(uid, process, address+512, consumer[:]); err != nil {
		t.Fatal(err)
	}
	if err := rates.publishEvent(m, oid, cqn, 11, event); err != nil {
		t.Fatal(err)
	}
	if err := backend.ApplyCongestionUpdate(dpa.CongestionUpdate{Token: 11, Probe: true, ReciprocalRate: 12288}); err != nil || rates.probeWire.Pending() != 1 || rates.events.Pending() != 0 || len(link.tx) != 2 {
		t.Fatal("duplicate probe did not coalesce", err)
	}
	if after, err := q.pacer.Interval(1500); err != nil || after != beforeRate*3 {
		t.Fatal("coalesced request lost rate update", after, err)
	}
	// Teardown through the real command handler detaches pacing and closes tokens.
	ownerStatus(t, m, dpa.DestroyObject, hwsRequest(uid, dpa.OutboxObject, oid, 16), 16, 0)
	if rates.events.Pending() != 0 || rates.probes.Pending() != 0 || q.pacer != nil {
		t.Fatal("outbox destroy retained pacing")
	}
	if err := rates.probes.MarkSent(probeID, now, 0); err != dpa.ErrClosed {
		t.Fatal("probe survived binding teardown", err)
	}
	ownerStatus(t, m, 0x401, cqDestroy, 16, 0)
	if m.cqs[cqn] != nil {
		t.Fatal("CQ pin survived outbox teardown")
	}
	if err := rates.publishEvent(m, oid, cqn, 11, event); err != dpa.ErrClosed {
		t.Fatal(err)
	}
}
