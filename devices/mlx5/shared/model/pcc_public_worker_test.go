// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"context"
	"debug/elf"
	"encoding/binary"
	"errors"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/pcc"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/roce"
	"testing"
	"time"
)

// Initialization RPCs are invoked by this fixture, not replaced. The actual
// public worker executes through the model scheduler and owned outbox/CQ path.
func testPublicPCCEmptyWorker(t *testing.T, m *Model, mem *memory, owner uint16, pid, hostUAR, pd uint32, raw []byte) {
	t.Helper()
	f, err := elf.NewFile(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	symbols, err := f.Symbols()
	if err != nil {
		t.Fatal(err)
	}
	functions := map[string]uint64{}
	for _, s := range symbols {
		functions[s.Name] = s.Value
	}
	p := m.dpaProcesses
	process := m.dpaProcessIDs[pid]
	if err := p.Map(owner, process, 0x90000000, 4096, dpa.Executable, []byte{0x73, 0, 0x10, 0}); err != nil {
		t.Fatal(err)
	}
	if err := p.Map(owner, process, 0x91000000, 65536, dpa.Readable|dpa.Writable, nil); err != nil {
		t.Fatal(err)
	}
	var callContext uint64
	call := func(name string, arg uint64) uint64 {
		t.Helper()
		if functions[name] == 0 {
			t.Fatal("missing public function", name)
		}
		state := dpa.Thread{PC: functions[name]}
		state.X[4] = callContext
		state.X[1], state.X[2], state.X[10] = 0x90000000, 0x9100fff0, arg
		for n := 0; n < 20; n++ {
			err := p.Run(context.Background(), owner, process, &state, 100000)
			if err == nil {
				if err := m.HandleEvents(); err != nil {
					t.Fatal(err)
				}
				continue
			}
			var trap *dpa.Trap
			if errors.As(err, &trap) && trap.Cause == "breakpoint" && state.PC == 0x90000000 {
				return state.X[10]
			}
			t.Fatalf("public %s: pc=%#x err=%v", name, state.PC, err)
		}
		t.Fatal("public RPC instruction budget", name)
		return 0
	}
	allocate := func(size uint64) uint64 {
		t.Helper()
		in := hwsRequest(owner, dpa.MemoryObject, 0, 80)
		binary.BigEndian.PutUint32(in[32:], pid)
		for uint64(4096)<<in[39] < size {
			in[39]++
		}
		id := mustCommand(t, m, dpa.CreateObject, in)
		out := ownerStatus(t, m, dpa.QueryObject, hwsRequest(owner, dpa.MemoryObject, id, 16), 80, 0)
		return binary.BigEndian.Uint64(out[40:])
	}
	size := call("pcc_rp_global_mem_size_get_rpc", 0)
	if size == 0 || size > 1<<20 {
		t.Fatal("public global size", size)
	}
	call("pcc_rp_global_mem_init_rpc", allocate(size))
	address := allocate(4096)
	var contextData [72]byte
	binary.LittleEndian.PutUint32(contextData[0x1c:], 1)
	binary.LittleEndian.PutUint64(contextData[0x38:], address+0x380)
	if err := p.Write(owner, process, address+0x300, contextData[:]); err != nil {
		t.Fatal(err)
	}
	thread := hwsRequest(owner, dpa.ThreadObject, 0, 144)
	binary.BigEndian.PutUint32(thread[32:], pid)
	binary.BigEndian.PutUint64(thread[40:], functions["pcc_dev_event_handle"])
	binary.BigEndian.PutUint64(thread[48:], address)
	binary.BigEndian.PutUint64(thread[72:], address+0x300)
	tid := mustCommand(t, m, dpa.CreateObject, thread)
	callContext = m.dpaThreads[tid].state.X[4]
	uar := hwsRequest(owner, dpa.UARObject, 0, 80)
	binary.BigEndian.PutUint32(uar[36:], pid)
	uarID := mustCommand(t, m, dpa.CreateObject, uar)
	outbox := hwsRequest(owner, dpa.OutboxObject, 0, 80)
	binary.BigEndian.PutUint32(outbox[32:], pid)
	binary.BigEndian.PutUint32(outbox[36:], uarID)
	binary.BigEndian.PutUint32(outbox[40:], 7)
	oid := mustCommand(t, m, dpa.CreateObject, outbox)
	modify := hwsRequest(owner, dpa.ProcessObject, pid, 272)
	binary.BigEndian.PutUint64(modify[16:], 8)
	binary.BigEndian.PutUint32(modify[104:], oid)
	ownerStatus(t, m, 0xa01, modify, 16, 0)
	mid, base, _, err := p.DUMEM(owner, process)
	if err != nil {
		t.Fatal(err)
	}
	cq := steeringRequest(owner, 272)
	cq[16] = 3
	binary.BigEndian.PutUint32(cq[20:], mid)
	set(cq[16:80], "cqc", "uar_page", uint64(uarID))
	set(cq[16:80], "cqc", "log_cq_size", 2)
	binary.BigEndian.PutUint32(cq[36:], tid)
	binary.BigEndian.PutUint64(cq[72:], address-base+0x200)
	binary.BigEndian.PutUint64(cq[80:], address-base+0x100)
	cq[92] = 0x80
	cqn := mustCommand(t, m, 0x400, cq)
	data := make([]byte, 0x200)
	binary.LittleEndian.PutUint32(data, 0x20200427)
	binary.LittleEndian.PutUint32(data[8:], cqn)
	binary.LittleEndian.PutUint32(data[12:], 2)
	binary.LittleEndian.PutUint64(data[16:], address+0x100)
	binary.LittleEndian.PutUint64(data[24:], address+0x200)
	binary.LittleEndian.PutUint64(data[32:], address+0x100)
	binary.LittleEndian.PutUint32(data[44:], 1)
	for i := 0; i < 4; i++ {
		data[0x100+i*64+63] = 0xf1
	}
	if err := p.Write(owner, process, address, data); err != nil {
		t.Fatal(err)
	}
	if result := call("pcc_rp_thread_init_rpc", address); result != 0 {
		t.Fatal("public worker init", result)
	}
	testPublicPCCLogger(t, m, mem, owner, pid, uarID, hostUAR, pd, allocate, call)
	start := hwsRequest(owner, dpa.ThreadObject, tid, 144)
	binary.BigEndian.PutUint64(start[16:], 3)
	binary.BigEndian.PutUint64(start[48:], address)
	binary.BigEndian.PutUint32(start[56:], 0x100)
	ownerStatus(t, m, 0xa01, start, 16, 0)
	if err := m.notifyDPAThread(owner, tid); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 100 && !m.cqs[cqn].armed; i++ {
		if err := m.HandleEvents(); err != nil {
			t.Fatal(err)
		}
	}
	state := m.dpaThreads[tid].state
	if err := m.pccWorkerReady(owner, process, m.cqs[cqn], true); err != nil {
		t.Fatalf("public worker failed to arm: pc=%#x retired=%d err=%v", state.PC, state.Retired, err)
	}
	t.Logf("public worker armed actual model CQ after %d instructions", state.Retired)
	hostQP := testPublicPCCChannel(t, m, mem, owner, pid, uarID, hostUAR, pd, allocate, call, functions)
	// Configure this fixture's nominal port consistently with the public
	// command above. Production attachments set this before initialization.
	m.linkRateMbps = 300000
	q := &rdmaQP{state: 3}
	m.rdmaQPs[0xf00000] = q
	config := hwsRequest(owner, dpa.PCCConfigObject, 0, 560)
	binary.BigEndian.PutUint32(config[24:], hostQP)
	config[28] = 1
	binary.BigEndian.PutUint64(config[32:], 1<<52)
	binary.BigEndian.PutUint32(config[48:], cqn)
	configID := mustCommand(t, m, dpa.CreateObject, config)
	binding := m.pccConfigs[configID].binding
	if q.pacer == nil || q.pccTX == nil {
		t.Fatal("public worker configuration did not attach network flow")
	}
	t.Run("configuration checkpoint with active PCC", func(t *testing.T) {
		verifyPublicPCCConfigurationCheckpoint(t, m, mem, configID, tid, cqn)
	})
	link := &testLink{}
	m.link = link
	drain := func() {
		t.Helper()
		for i := 0; i < 100; i++ {
			if err := m.HandleEvents(); err != nil {
				t.Fatal(err)
			}
			if binding.events.Pending() == 0 && m.cqs[cqn].armed {
				return
			}
		}
		t.Fatalf("public worker did not drain events: pending=%d armed=%v pc=%#x", binding.events.Pending(), m.cqs[cqn].armed, state.PC)
	}
	initialFrame, err := roce.Encode(roce.Packet{Opcode: roce.WriteOnly, QPN: 0xf00000, AckRequest: true, Length: 1424, Payload: make([]byte, 1424)})
	if err != nil {
		t.Fatal(err)
	}
	if !m.transmitRDMAFrame(q, time.Now(), initialFrame) {
		t.Fatal("initial model TX rejected")
	}
	drain()
	if interval, err := q.pacer.Interval(1500); err != nil || interval != 40*time.Nanosecond {
		t.Fatal("public initial rate", interval, err)
	}
	peer := [6]byte{2, 3, 4, 5, 6, 7}
	copy(q.context[62:68], peer[:])
	packet := roce.Packet{Opcode: roce.CNP, QPN: 0xf00000, DestinationMAC: m.port.mac}
	foreign, err := roce.Encode(packet)
	if err != nil {
		t.Fatal(err)
	}
	sequence := q.pccTX.sequence
	if err := m.receiveRDMAAt(foreign, time.Now()); err != nil || q.pccTX.sequence != sequence || binding.events.Pending() != 0 {
		t.Fatal("foreign CNP reached public worker", err)
	}
	packet.SourceMAC = peer
	cnp, err := roce.Encode(packet)
	if err != nil {
		t.Fatal(err)
	}
	var first time.Duration
	for i := 0; i < 8; i++ {
		if err := m.receiveRDMAAt(cnp, time.Now()); err != nil {
			t.Fatal(err)
		}
		drain()
		interval, err := q.pacer.Interval(1500)
		if err != nil || interval <= 40*time.Nanosecond {
			t.Fatal("public CNP did not throttle model pacer", interval, err)
		}
		if i == 0 {
			first = interval
		}
		if i == 7 && interval <= first {
			t.Fatal("repeated CNP did not further throttle", interval, first)
		}
		t.Logf("public worker CNP %d: model 1500-byte interval %s", i+1, interval)
	}
	if len(link.tx) != 1 {
		t.Fatal("CNP ingress emitted unexpected packets", len(link.tx))
	}
	now := time.Now()
	frame := make([]byte, 1500)
	if !m.transmitRDMAFrame(q, now, frame) {
		t.Fatal("paced flow failed first post-congestion send")
	}
	deadline := q.pacer.Next()
	if !deadline.After(now.Add(40 * time.Nanosecond)) {
		t.Fatal("congestion did not delay packet deadline")
	}
	drain()
	if q.pacer.Next() != deadline {
		t.Fatal("subsequent rate update changed committed serialization debt")
	}
	if m.transmitRDMAFrame(q, now, frame) || len(link.tx) != 2 {
		t.Fatal("public rate update did not gate packet transmission")
	}
	if !m.transmitRDMAFrame(q, deadline, frame) || len(link.tx) != 3 {
		t.Fatal("paced packet did not resume at deadline")
	}
	drain()
	// Exercise both adapters' real request/response paths over captured link
	// frames, with a controlled independent peer clock and link backpressure.
	copy(m.roceAddresses[0][12:16], []byte{192, 0, 2, 1})
	m.roceAddresses[0][27] = 2
	copy(q.context[52:56], []byte{192, 0, 2, 2})
	probeTime := time.Now()
	beforeRTT := q.pccTX.sequence
	if err := binding.queueProbe(m, 0xf00000, probeTime); err != nil {
		t.Fatal(err)
	}
	link.blocked = true
	if err := m.pumpRDMAAt(probeTime); err != nil || len(link.tx) != 3 || q.pccTX.sequence != beforeRTT {
		t.Fatal("rejected probe emitted event", err)
	}
	link.blocked = false
	if err := m.pumpRDMAAt(probeTime.Add(time.Microsecond)); err != nil || len(link.tx) != 4 || q.pccTX.sequence != beforeRTT+1 {
		t.Fatal("accepted probe missing", err)
	}
	drain()
	request, err := roce.Decode(link.tx[3])
	if err != nil {
		t.Fatal(err)
	}
	remote, err := newProfileModel(mem)
	if err != nil {
		t.Fatal(err)
	}
	remote.pccReactionPoint = true
	remote.port.mac = request.DestinationMAC
	remote.started = probeTime.Add(-100 * time.Microsecond)
	copy(remote.roceAddresses[0][12:16], request.DestinationIP[:])
	remote.roceAddresses[0][27] = 2
	remoteLink := &testLink{blocked: true}
	remote.link = remoteLink
	if err := remote.receiveRDMAAt(link.tx[3], probeTime.Add(2*time.Microsecond)); err != nil {
		t.Fatal(err)
	}
	if err := remote.pumpRDMAAt(probeTime.Add(3 * time.Microsecond)); err != nil || len(remoteLink.tx) != 0 || remote.pccResponder.Pending() != 1 {
		t.Fatal("blocked response lost", err)
	}
	if err := remote.receiveRDMAAt(link.tx[3], probeTime.Add(4*time.Microsecond)); err != nil || remote.pccResponder.Pending() != 1 {
		t.Fatal("duplicate queued response", err)
	}
	remoteLink.blocked = false
	if err := remote.pumpRDMAAt(probeTime.Add(5 * time.Microsecond)); err != nil || len(remoteLink.tx) != 1 || remote.pccResponder.Pending() != 0 {
		t.Fatal("response not transmitted", err)
	}
	reply, err := roce.Decode(remoteLink.tx[0])
	if err != nil {
		t.Fatal(err)
	}
	if rx, tx, err := pcc.Match(request, reply); err != nil || rx != 102000 || tx != 105000 {
		t.Fatal("remote timestamps changed under backpressure", rx, tx, err)
	}
	bad := reply
	bad.SourceMAC[5] ^= 1
	badFrame, err := roce.Encode(bad)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.receiveRDMAAt(badFrame, probeTime.Add(6*time.Microsecond)); err != nil || binding.probes.Pending() != 1 || q.pccTX.sequence != beforeRTT+1 {
		t.Fatal("foreign reply completed", err)
	}
	replyFrame, err := roce.Encode(reply)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.receiveRDMAAt(replyFrame, probeTime.Add(6*time.Microsecond)); err != nil {
		t.Fatal(err)
	}
	drain()
	if binding.probes.Pending() != 0 || binding.probeWire.Pending() != 0 || q.pccTX.sequence != beforeRTT+2 || len(link.tx) != 4 {
		t.Fatal("public worker wire RTT lifecycle")
	}
	if err := m.receiveRDMAAt(replyFrame, probeTime.Add(7*time.Microsecond)); err != nil || q.pccTX.sequence != beforeRTT+2 {
		t.Fatal("duplicate RTT", err)
	}
	testPublicPCCPriorityWire(t, m, binding, q, link, functions, drain)
	ownerStatus(t, m, dpa.DestroyObject, hwsRequest(owner, dpa.PCCConfigObject, configID, 16), 16, 0)
	if q.pacer != nil || q.pccTX != nil {
		t.Fatal("public worker teardown retained flow")
	}
	delete(m.rdmaQPs, 0xf00000)
}
