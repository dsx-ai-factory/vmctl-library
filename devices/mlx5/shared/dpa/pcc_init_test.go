// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import (
	"bytes"
	"context"
	"debug/elf"
	"encoding/binary"
	"errors"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dma"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/queue"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/rc"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// This optional integration exercises vendor device routines, not host FlexIO
// startup, NIC firmware, or a Weave traffic specification.
func TestPublicSPCXInitialization(t *testing.T) {
	root := os.Getenv("VMCTL_PUBLIC_PCC_FIXTURES")
	if root == "" {
		t.Skip("public SDK fixture directory not supplied")
	}
	raw, err := os.ReadFile(filepath.Join(root, "spcx-device-7f588.elf"))
	if err != nil {
		t.Fatal(err)
	}
	f, err := elf.NewFile(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	symbols, err := f.Symbols()
	if err != nil {
		t.Fatal(err)
	}
	functions := map[string]uint64{}
	for _, s := range symbols {
		functions[s.Name] = s.Value
	}
	libs := make(map[string][]byte)
	for _, name := range []string{"libflexio-al.so", "libflexio-al-cp.so"} {
		libs[name], err = os.ReadFile(filepath.Join(root, "sdk/opt/mellanox/flexio/lib/cx9", name))
		if err != nil {
			t.Fatal(err)
		}
	}
	p, err := NewProcesses(1, 16, 2<<20, 2<<20)
	if err != nil {
		t.Fatal(err)
	}
	id, _, err := p.CreateImage(1, raw, libs)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Reset()
	for _, m := range []struct {
		addr, size uint64
		perm       Permission
		initial    []byte
	}{
		{0x90000000, 4, Executable, []byte{0x73, 0, 0x10, 0}},
		{0x91000000, 65536, Readable | Writable, nil},
		{0x92000000, 4096, Readable | Writable, nil},
	} {
		if err := p.Map(1, id, m.addr, m.size, m.perm, m.initial); err != nil {
			t.Fatal(err)
		}
	}
	// Public get_thread_ctx/get_thread_id use tp -> +0x20 -> +0x1c.
	// Give this single test thread an actual mapped context and identity.
	threadContext := make([]byte, 4096)
	binary.LittleEndian.PutUint64(threadContext[8:], 123)
	binary.LittleEndian.PutUint64(threadContext[0x20:], 0x95000100)
	binary.LittleEndian.PutUint32(threadContext[0x11c:], 1)
	// Public PCC host setup supplies a four-byte worker index as TLS (index zero).
	binary.LittleEndian.PutUint64(threadContext[0x138:], 0x95000200)
	if err := p.Map(1, id, 0x95000000, uint64(len(threadContext)), Readable|Writable, threadContext); err != nil {
		t.Fatal(err)
	}
	// Selection is an owned resource; doorbell processing remains independently
	// required and cannot succeed merely because this binding exists.
	if err := p.BindUARExtension(1, id, 0, 123); err != nil {
		t.Fatal(err)
	}
	call := func(name string, args ...uint64) uint64 {
		t.Helper()
		pc, ok := functions[name]
		if !ok {
			t.Fatal("missing public symbol", name)
		}
		state := Thread{PC: pc}
		state.X[1] = 0x90000000
		state.X[2] = 0x9100fff0
		state.X[4] = 0x95000000
		for i, a := range args {
			state.X[10+i] = a
		}
		for n := 0; n < 20; n++ {
			err := p.Run(context.Background(), 1, id, &state, 100000)
			if err == nil {
				continue
			}
			var trap *Trap
			if errors.As(err, &trap) && trap.Cause == "breakpoint" && state.PC == 0x90000000 {
				t.Logf("%s returned %#x after %d instructions", name, state.X[10], state.Retired)
				return state.X[10]
			}
			t.Fatalf("%s after %d instructions: %v; x10..17=%#v", name, state.Retired, err, state.X[10:18])
		}
		t.Fatal("vendor routine exceeded instruction budget", name)
		return 0
	}
	// Execute the shipped getters against our event encoding, independently
	// checking wire byte order with actual vendor instructions.
	event, err := (PCCEvent{QPN: 0x123456, FlowTag: 0x12345678, Sequence: 0x34567890, Timestamp: 0x456789ab, VHCA: 7, Type: 3, Subtype: 2, Port: 1, Plane: 2, Flags: 0x80, HopLimit: 64, Specific: [4]uint32{0x11121314, 0x00030004, 0x00123456, 0}}).Encode()
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Map(1, id, 0x96000000, 4096, Readable|Writable, event[:]); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]uint32{
		"doca_pcc_dev_get_ev_attr":       0x80110203,
		"doca_pcc_dev_get_flowtag":       0x12345678,
		"doca_pcc_dev_get_sn":            0x34567890,
		"doca_pcc_dev_get_timestamp":     0x456789ab,
		"doca_pcc_dev_get_roce_tx_cntrs": 0x00030004,
	} {
		if got := uint32(call(name, 0x96000000)); got != want {
			t.Fatalf("%s: %#x want %#x", name, got, want)
		}
	}
	if err := p.Unmap(1, id, 0x96000000); err != nil {
		t.Fatal(err)
	}
	ticks := uint64(0x123456789)
	if err := p.BindTimeSource(1, id, func() uint64 { return ticks }); err != nil {
		t.Fatal(err)
	}
	if got := call("doca_pcc_dev_get_timer"); got != ticks {
		t.Fatal("public 64-bit timer", got)
	}
	ticks += 100
	if got := uint32(call("doca_pcc_dev_get_timer_lo")); got != uint32(ticks) {
		t.Fatal("public 32-bit timer", got)
	}
	if got := call("flexio_dev_get_thread_id"); got != 1 {
		t.Fatal("incorrect vendor thread identity", got)
	}
	size := call("pcc_rp_global_mem_size_get_rpc")
	if size == 0 || size > 1<<20 {
		t.Fatal("invalid public global memory size", size)
	}
	if err := p.BindHeap(1, id, 1, 0x93000000, 1<<20, 12); err != nil {
		t.Fatal(err)
	}
	allocation := memoryWire(CreateObject, 1, 0)
	binary.BigEndian.PutUint32(allocation[32:], 1)
	for uint64(4096)<<allocation[39] < size {
		allocation[39]++
	}
	var memoryReply [80]byte
	if status := p.MemoryCommand(1, allocation, memoryReply[:]); status != 0 {
		t.Fatal("global memory allocation", status)
	}
	memoryID := binary.BigEndian.Uint32(memoryReply[8:])
	if status := p.MemoryCommand(1, memoryWire(QueryObject, 1, memoryID), memoryReply[:]); status != 0 {
		t.Fatal("global memory query", status)
	}
	call("pcc_rp_global_mem_init_rpc", binary.BigEndian.Uint64(memoryReply[40:]))
	// Public FlexIO stdio.h requires a message stream before printf. Execute
	// the vendor setup routine; never replace its FILE or print callbacks.
	// Layout comes from rpc_msg_stream_cfg in this pinned public device ELF.
	stream := make([]byte, 0x4000)
	binary.LittleEndian.PutUint32(stream[8:], 1)
	stream[0x10] = 4  // 16 entries
	stream[0x11] = 4  // 16 completion entries
	stream[0x12] = 9  // 512-byte message slots
	stream[0x18] = 11 // 2 KiB data buffer
	for offset, address := range map[int]uint64{
		0x28: 0x94002000, 0x30: 0x96000000,
		0x38: 0x94000800, 0x40: 0x94001000,
		0x48: 0x94000100, 0x50: 0x94000200,
		0x58: 0x94000400, 0x60: 0x94000300,
	} {
		binary.LittleEndian.PutUint64(stream[offset:], address)
	}
	if err := p.Map(1, id, 0x96000000, 16*512, Readable|Writable, nil); err != nil {
		t.Fatal(err)
	}
	// Empty CQ: invalid opcode, device ownership. Only a queue backend may
	// publish actual completions; this harness must not fabricate them.
	for i := 0; i < 16; i++ {
		stream[0x1000+i*64+63] = 0xf1
	}
	if err := p.Map(1, id, 0x94000000, uint64(len(stream)), Readable|Writable, stream); err != nil {
		t.Fatal(err)
	}
	if result := call("rpc_msg_stream_cfg", 0x94000000); result != 0 {
		t.Fatal("vendor stream setup failed", result)
	}
	endpoint, err := newPCCStreamHost()
	if err != nil {
		t.Fatal(err)
	}
	defer endpoint.host.Close()
	if err := p.BindUAR(1, id, 77); err != nil {
		t.Fatal(err)
	}
	if err := p.BindOutboxConfiguration(1, id, 3, 77); err != nil {
		t.Fatal(err)
	}
	if err := p.SetDefaultOutbox(1, id, 3); err != nil {
		t.Fatal(err)
	}
	if got := call("flexio_dev_outbox_config", 0, 3); got != 0 {
		t.Fatal("vendor outbox selection", got)
	}
	if err := p.AttachConfiguredOutbox(1, id, 3, 0, endpoint); err != nil {
		t.Fatal(err)
	}
	call("doca_pcc_dev_user_init", 0x92000000)
	if endpoint.received == 0 || endpoint.received != endpoint.completions {
		t.Fatal("missing message delivery/completion", endpoint.received, endpoint.completions)
	}
	t.Logf("delivered %d vendor log messages", endpoint.received)
	var receiveCQE [64]byte
	if err := endpoint.host.Read(12288, receiveCQE[:]); err != nil {
		t.Fatal(err)
	}
	if receiveCQE[63]>>4 != 2 || binary.BigEndian.Uint32(receiveCQE[44:]) == 0 || endpoint.receive.Consumer() != endpoint.received {
		t.Fatal("missing host receive completion", receiveCQE)
	}

	for i := uint32(0); i < endpoint.received; i++ {
		var message [512]byte
		if err := endpoint.host.Read(uint64(i)*512, message[:]); err != nil {
			t.Fatal(err)
		}
		t.Logf("vendor message: %s", bytes.TrimRight(message[:], "\x00"))
	}
	// Initialize a real empty four-entry PCC worker ring with the public RPC.
	worker := make([]byte, 4096)
	binary.LittleEndian.PutUint32(worker, 0x20200427)
	binary.LittleEndian.PutUint32(worker[8:], 7)
	binary.LittleEndian.PutUint32(worker[12:], 2)
	binary.LittleEndian.PutUint64(worker[16:], 0x97000100)
	binary.LittleEndian.PutUint64(worker[24:], 0x97000200)
	binary.LittleEndian.PutUint64(worker[32:], 0x97000100)
	binary.LittleEndian.PutUint32(worker[44:], 1)
	for i := 0; i < 4; i++ {
		worker[0x100+i*64+63] = 0xf1
	}
	if err := p.Map(1, id, 0x97000000, 4096, Readable|Writable, worker); err != nil {
		t.Fatal(err)
	}
	if got := call("pcc_rp_thread_init_rpc", 0x97000000); got != 0 {
		t.Fatal(got)
	}
	handler := Thread{PC: functions["pcc_dev_event_handle"]}
	handler.X[2], handler.X[4], handler.X[10] = 0x9100fff0, 0x95000000, 0x97000000
	var handlerErr error
	for n := 0; n < 20; n++ {
		handlerErr = p.Run(context.Background(), 1, id, &handler, 100000)
		if handlerErr != nil {
			break
		}
	}
	var handlerStop *ThreadStop
	if !errors.As(handlerErr, &handlerStop) || handlerStop.Reason != ThreadWaiting || !endpoint.workerArmed {
		t.Fatalf("public PCC worker: retired=%d pc=%#x armed=%v err=%v regs=%#v", handler.Retired, handler.PC, endpoint.workerArmed, handlerErr, handler.X)
	}
	t.Logf("public PCC worker armed empty CQ and rescheduled after %d instructions", handler.Retired)
	endpoint.channel = newPCCChannel(t, p.entries[id].memory)
	defer endpoint.channel.host.Close()
	if got := call("pcc_cmd_chnl_init_global_data_ptr_rpc", 0x98000000); got != 0 {
		t.Fatal(got)
	}
	var control ControlChannel
	command, encodeErr := control.BeginPortUpdate(0, 300, true)
	if encodeErr != nil {
		t.Fatal(encodeErr)
	}
	if err := endpoint.channel.receive.Deliver(p.entries[id].memory, 4, command[:]); err != nil {
		t.Fatal(err)
	}
	channelThread := Thread{PC: functions["flexio_dev_outbox_config"]}
	channelThread.X[1], channelThread.X[2], channelThread.X[4], channelThread.X[11] = 0x90000000, 0x9100fff0, 0x95000000, 3
	err = p.Run(context.Background(), 1, id, &channelThread, 100)
	var bootstrapTrap *Trap
	if !errors.As(err, &bootstrapTrap) || bootstrapTrap.PC != 0x90000000 {
		t.Fatalf("command outbox bootstrap: %v", err)
	}
	channelThread.PC = functions["flexio_dev_outbox_config_uar_extension"]
	channelThread.X[10], channelThread.X[11] = 0, 0
	err = p.Run(context.Background(), 1, id, &channelThread, 100)
	if !errors.As(err, &bootstrapTrap) || bootstrapTrap.PC != 0x90000000 || channelThread.X[10] != 0 {
		t.Fatalf("command extension bootstrap: %v", err)
	}
	channelThread.PC = functions["pcc_cmd_chnl_event_handle"]
	channelThread.X[2], channelThread.X[4], channelThread.X[10] = 0x9100fff0, 0x95000000, 0x98000000
	for n := 0; n < 20; n++ {
		handlerErr = p.Run(context.Background(), 1, id, &channelThread, 100000)
		if handlerErr != nil {
			break
		}
	}
	if !errors.As(handlerErr, &handlerStop) || handlerStop.Reason != ThreadWaiting || endpoint.channel.replies != 1 {
		t.Fatalf("public command channel retired=%d pc=%#x replies=%d err=%v regs=%#v", channelThread.Retired, channelThread.PC, endpoint.channel.replies, handlerErr, channelThread.X)
	}
	var commandReply [20]byte
	if err := endpoint.channel.host.Read(0, commandReply[:]); err != nil {
		t.Fatal(err)
	}
	if binary.LittleEndian.Uint32(commandReply[:]) != 0x8000 || endpoint.channel.armed != endpoint.channel.cq || endpoint.channel.send.Consumer() != 1 {
		t.Fatalf("command reply or completion mismatch: %x", commandReply)
	}
	if err := control.Deliver(commandReply[:]); err != nil {
		t.Fatal("actual port update reply rejected", err)
	}
	if status, err := control.TakePortUpdate(); err != nil || status != 0 {
		t.Fatal("actual port update completion", status, err)
	}
	if got := call("doca_pcc_dev_get_port_speed", 0); got != 300 {
		t.Fatal("port setup not applied", got)
	}
	t.Logf("command channel processed port setup and sent %d replies", endpoint.channel.replies)
	// Exercise PPCC through the actual public command handler and duplex queues.
	// The loaded program owns slot state and parameter validation.
	index := 0
	cardPort := uint8(0)
	exchange := func(command, slot, parameter, value uint32) uint32 {
		t.Helper()
		register := make([]byte, PPCCRegisterSize)
		binary.BigEndian.PutUint32(register, 1<<16|command)
		binary.BigEndian.PutUint32(register[4:], parameter<<16|slot)
		binary.BigEndian.PutUint32(register[8:], value)
		token := uint16(index + 1)
		packet, err := EncodePPCCPort(register, token, cardPort)
		if err != nil {
			t.Fatal(err)
		}
		if err := endpoint.channel.receive.Deliver(p.entries[id].memory, uint16(5+index), packet); err != nil {
			t.Fatal(err)
		}
		if err := p.TriggerThread(1, id, &channelThread); err != nil {
			t.Fatal(err)
		}
		channelThread.PC = functions["pcc_cmd_chnl_event_handle"]
		channelThread.X[2], channelThread.X[4], channelThread.X[10] = 0x9100fff0, 0x95000000, 0x98000000
		for n := 0; n < 20; n++ {
			handlerErr = p.Run(context.Background(), 1, id, &channelThread, 100000)
			if handlerErr != nil {
				break
			}
		}
		if !errors.As(handlerErr, &handlerStop) || handlerStop.Reason != ThreadWaiting || endpoint.channel.replies != uint32(index+2) {
			t.Fatalf("PPCC command %d replies=%d err=%v", command, endpoint.channel.replies, handlerErr)
		}
		// These basic commands return the 12-byte register prefix.
		reply := make([]byte, 20)
		if err := endpoint.channel.host.Read(uint64((index+1)%4)*512, reply); err != nil {
			t.Fatal(err)
		}
		endpoint.channel.hostPosted++ // Repost the consumed host buffer after reading.
		result, status, err := DecodePPCCPort(reply, token, cardPort)
		if err != nil || status != 0 {
			t.Fatalf("PPCC command %d reply=%x status=%d err=%v", command, reply, status, err)
		}
		index++
		return binary.BigEndian.Uint32(result[8:])
	}
	exchange(1, 0, 0, 0)
	exchange(2, 15, 0, 0)
	// Round-trip the public Weave RP profile through the loaded program, then
	// restore each original parameter before the following traffic fixtures.
	for parameter, value := range []uint32{400, 6553, 63570, 69468, 96, 1700, 200000, 13000, 250000, 524288, 0, 1, 1, 0, 2097152, 1, 1, 0, 0} {
		old := exchange(6, 0, uint32(parameter), 0)
		exchange(8, 0, uint32(parameter), value)
		if got := exchange(6, 0, uint32(parameter), 0); got != value {
			t.Fatalf("PPCC parameter %d got=%d want=%d", parameter, got, value)
		}
		exchange(8, 0, uint32(parameter), old)
	}

	for _, spec := range [][2]uint32{{22, 1}, {23, 3}, {24, 1}} {
		old := exchange(6, 0, spec[0], 0)
		exchange(8, 0, spec[0], spec[1])
		if got := exchange(6, 0, spec[0], 0); got != spec[1] {
			t.Fatalf("PPCC plane parameter %d got=%d want=%d", spec[0], got, spec[1])
		}
		exchange(8, 0, spec[0], old)
	}

	// The same public PCC process owns both card ports. Verify independent
	// parameters through its real command handler before restoring port zero.
	firstPortValue := exchange(6, 0, 0, 0)
	cardPort = 1
	exchange(1, 0, 0, 0)
	secondPortValue := exchange(6, 0, 0, 0)
	exchange(8, 0, 0, 321)
	if got := exchange(6, 0, 0, 0); got != 321 {
		t.Fatalf("second card port parameter got %d", got)
	}
	cardPort = 0
	if got := exchange(6, 0, 0, 0); got != firstPortValue {
		t.Fatalf("second port modified first port: %d", got)
	}
	cardPort = 1
	exchange(8, 0, 0, secondPortValue)
	cardPort = 0

	// Provision actual owned table storage through the shared runtime API.
	if err := p.ProvisionPCCTable(1, id, 256); err != nil {
		t.Fatal(err)
	}
	endpoint.events, err = NewPCCEvents(1, id, 4)
	if err != nil {
		t.Fatal(err)
	}
	defer endpoint.events.Close()
	endpoint.process = id
	endpoint.pacer, err = rc.NewPacer(300_000_000_000)
	if err != nil {
		t.Fatal(err)
	}
	if err := endpoint.pacer.SetReciprocal(8192); err != nil {
		t.Fatal(err)
	}
	if interval, err := endpoint.pacer.Interval(1500); err != nil || interval != 80*time.Nanosecond {
		t.Fatal(interval, err)
	}
	// Generation one forces the public new-flow path instead of matching an
	// uninitialized zero table entry; low13 bits select the flow-table index.
	ticks = 1000000 // Event timestamps and the worker clock share one time domain.
	tx, err := (PCCEvent{Type: 3, QPN: 0x123, FlowTag: 0x2001, Sequence: 1, Timestamp: 1000000, Port: 0, Specific: [4]uint32{999000, 0x00010020, 0, 0}}).Encode()
	if err != nil {
		t.Fatal(err)
	}
	var txCQE [64]byte
	copy(txCQE[:], tx[:])
	binary.BigEndian.PutUint16(txCQE[:], 1) // Fixture-owned event token.
	ring := dma.Ring{Pages: []uint64{0x97000000}, PageShift: 12, BaseOffset: 0x100, LogSize: 2, LogStride: 6}
	if err := endpoint.events.Publish(1, 0x123, func() error { return queue.Publish(p.entries[id].memory, ring, 0, txCQE[:]) }); err != nil {
		t.Fatal(err)
	}
	if err := p.TriggerThread(1, id, &handler); err != nil {
		t.Fatal(err)
	}
	for n := 0; n < 20; n++ {
		handlerErr = p.Run(context.Background(), 1, id, &handler, 100000)
		if handlerErr != nil {
			break
		}
	}
	if !errors.As(handlerErr, &handlerStop) || handlerStop.Reason != ThreadWaiting {
		t.Fatalf("public PCC TX: retired=%d pc=%#x err=%v regs=%#v", handler.Retired, handler.PC, handlerErr, handler.X)
	}
	if endpoint.congestion == nil || endpoint.congestion.Token != 1 || endpoint.congestion.ReciprocalRate != 4096 || endpoint.workerConsumed != 1 || endpoint.events.Pending() != 0 {
		t.Fatalf("missing vendor rate update: %+v", endpoint.congestion)
	}
	if interval, err := endpoint.pacer.Interval(1500); err != nil || interval != 40*time.Nanosecond {
		t.Fatal("vendor update did not change pacing", interval, err)
	}
	t.Logf("public TX event produced rate update %+v and rearmed CQ", *endpoint.congestion)

	var firstCNPInterval time.Duration
	for sequence := uint32(2); sequence <= 9; sequence++ {
		ticks += 1000
		// Feed a real CNP event to the already initialized, unchanged public worker.
		cnp, err := (PCCEvent{Type: 2, QPN: 0x123, FlowTag: 0x2001, Sequence: sequence, Timestamp: uint32(ticks), Specific: [4]uint32{uint32(ticks), sequence, 1, 0}}).Encode()
		if err != nil {
			t.Fatal(err)
		}
		var cnpCQE [64]byte
		copy(cnpCQE[:], cnp[:])
		binary.BigEndian.PutUint16(cnpCQE[:], uint16(sequence))
		endpoint.congestion = nil
		if err := endpoint.events.Publish(uint16(sequence), 0x123, func() error { return queue.Publish(p.entries[id].memory, ring, sequence-1, cnpCQE[:]) }); err != nil {
			t.Fatal(err)
		}
		if err := p.TriggerThread(1, id, &handler); err != nil {
			t.Fatal(err)
		}
		for n := 0; n < 20; n++ {
			handlerErr = p.Run(context.Background(), 1, id, &handler, 100000)
			if handlerErr != nil {
				break
			}
		}
		if !errors.As(handlerErr, &handlerStop) || handlerStop.Reason != ThreadWaiting {
			t.Fatalf("public PCC CNP: retired=%d pc=%#x err=%v regs=%#v", handler.Retired, handler.PC, handlerErr, handler.X)
		}
		if endpoint.congestion == nil || endpoint.congestion.Token != uint16(sequence) || endpoint.workerConsumed != sequence || endpoint.events.Pending() != 0 {
			t.Fatalf("missing CNP update: %+v", endpoint.congestion)
		}

		interval, err := endpoint.pacer.Interval(1500)
		if err != nil || interval <= 40*time.Nanosecond {
			t.Fatal("CNP did not throttle actual pacer", interval, err)
		}
		if sequence == 2 {
			firstCNPInterval = interval
		}
		if sequence == 9 && interval <= firstCNPInterval {
			t.Fatal("later congestion did not further reduce rate", interval, firstCNPInterval)
		}
		t.Logf("public CNP event produced rate update %+v, packet interval %s", *endpoint.congestion, interval)
	}
	// Execute the public non-returning thread services, retaining the process.
	for name, reason := range map[string]ThreadStopReason{
		"flexio_dev_thread_reschedule": ThreadWaiting,
		"flexio_dev_thread_finish":     ThreadFinished,
		"flexio_dev_thread_retrigger":  ThreadRetrigger,
	} {
		pc, ok := functions[name]
		if !ok {
			t.Fatal("missing public routine", name)
		}
		state := Thread{PC: pc}
		state.X[2] = 0x9100fff0
		state.X[4] = 0x95000000
		err := p.Run(context.Background(), 1, id, &state, 100)
		var stop *ThreadStop
		if !errors.As(err, &stop) || stop.Reason != reason {
			t.Fatal(name, err)
		}
		t.Logf("%s stopped with reason %d after %d instructions", name, reason, state.Retired)
		if status, exited, err := p.Status(1, id); err != nil || exited || status != 0 {
			t.Fatal(status, exited, err)
		}
	}
	// Execute public configuration and host-copy routines against keyed memory.
	hostWindowSpace, err := NewSpace(4096, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer hostWindowSpace.Close()
	if err := hostWindowSpace.Map(0x10000, 4096, Readable|Writable, nil); err != nil {
		t.Fatal(err)
	}
	if err := p.BindWindow(1, id, 9, &testHostWindow{hostWindowSpace, 23}); err != nil {
		t.Fatal(err)
	}
	// Configuration belongs to a thread, so run the three vendor routines in the
	// same architectural state (ordinary calls above intentionally use new ones).
	windowThread := Thread{}
	windowThread.X[2] = 0x9100fff0
	windowThread.X[4] = 0x95000000
	windowCall := func(name string, args ...uint64) {
		windowThread.PC = functions[name]
		windowThread.X[1] = 0x90000000
		for i, a := range args {
			windowThread.X[10+i] = a
		}
		err := p.Run(context.Background(), 1, id, &windowThread, 10000)
		var trap *Trap
		if !errors.As(err, &trap) || trap.Cause != "breakpoint" || windowThread.PC != 0x90000000 || windowThread.X[10] != 0 {
			t.Fatal(name, err, windowThread.X[10])
		}
	}
	windowCall("flexio_dev_multi_window_config", 0, 9, 23)
	payload := []byte("actual public host window transfer")
	if err := p.Write(1, id, 0x92000000, payload); err != nil {
		t.Fatal(err)
	}
	windowCall("flexio_dev_multi_window_copy_to_host", 0, 0x10000, 0x92000000, uint64(len(payload)))
	got := make([]byte, len(payload))
	if err := hostWindowSpace.Read(0x10000, got); err != nil || !bytes.Equal(got, payload) {
		t.Fatal(err, got)
	}
	windowCall("flexio_dev_multi_window_copy_from_host", 0, 0x92000100, 0x10000, uint64(len(payload)))
	if err := p.Read(1, id, 0x92000100, got); err != nil || !bytes.Equal(got, payload) {
		t.Fatal(err, got)
	}
	t.Log("public window routines copied actual host memory in both directions")
	// Run the complete vendor synchronous dispatcher, including its saved context,
	// argument-unpack callback, host result publication and reschedule syscall.
	var savePointer [8]byte
	binary.LittleEndian.PutUint64(savePointer[:], 0x95000200)
	if err := p.Write(1, id, 0x95000140, savePointer[:]); err != nil {
		t.Fatal(err)
	}
	descriptor := make([]byte, 64)
	binary.LittleEndian.PutUint64(descriptor[32:], functions["pcc_rp_global_mem_size_get_rpc"])
	binary.LittleEndian.PutUint32(descriptor, 23)
	binary.LittleEndian.PutUint16(descriptor[4:], 9)
	binary.LittleEndian.PutUint64(descriptor[8:], 0x10080)
	binary.LittleEndian.PutUint64(descriptor[16:], functions["_dpacc_flexio_dev_arg_unpack_pcc_rp_global_mem_size_get_rpc"])
	if err := p.Write(1, id, 0x92000200, descriptor); err != nil {
		t.Fatal(err)
	}
	dispatcher, err := p.CreateThread(1, id, ThreadCreate{Owner: 1, Process: 1, Entry: functions["flexio_hw_rpc"], Argument: 0x92000200, Context: 0x95000100}, 0x97000000, 0x20000, 65536, 123)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.TriggerThread(1, id, dispatcher); err != nil {
		t.Fatal(err)
	}
	err = p.Run(context.Background(), 1, id, dispatcher, 10000)
	var stopped *ThreadStop
	if !errors.As(err, &stopped) || stopped.Reason != ThreadWaiting {
		t.Fatal("vendor RPC dispatcher", err)
	}
	var result [16]byte
	if err := hostWindowSpace.Read(0x10080, result[:]); err != nil {
		t.Fatal(err)
	}
	if binary.LittleEndian.Uint64(result[:]) != 1 || binary.LittleEndian.Uint64(result[8:]) != size {
		t.Fatal("actual RPC result", result)
	}
	t.Logf("public RPC dispatcher published size %#x and rescheduled after %d instructions", size, dispatcher.Retired)
	if err := p.DestroyThread(1, id, dispatcher); err != nil {
		t.Fatal(err)
	}

	finishPC, ok := functions["flexio_dev_process_finish"]
	if !ok {
		t.Fatal("missing public finish routine")
	}
	finish := Thread{PC: finishPC}
	finish.X[2] = 0x9100fff0
	err = p.Run(context.Background(), 1, id, &finish, 100)
	var exit *ProcessExit
	if !errors.As(err, &exit) || exit.Status != 0x40 {
		t.Fatal("vendor process finish did not terminate", err)
	}
	if status, exited, err := p.Status(1, id); err != nil || !exited || status != 0x40 {
		t.Fatal(status, exited, err)
	}
}
