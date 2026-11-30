// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"context"
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
	"testing"
)

func testPublicPCCChannel(t *testing.T, m *Model, mem *memory, owner uint16, pid, uarID, hostUAR, pd uint32, allocate func(uint64) uint64, call func(string, uint64) uint64, functions map[string]uint64) uint32 {
	t.Helper()
	process := m.dpaProcessIDs[pid]
	mid, base, _, err := m.dpaProcesses.DUMEM(owner, process)
	if err != nil {
		t.Fatal(err)
	}
	address := allocate(32768)
	var threadContext [72]byte
	binary.LittleEndian.PutUint32(threadContext[0x1c:], 2)
	binary.LittleEndian.PutUint64(threadContext[0x38:], address+0x3080)
	if err := m.dpaProcesses.Write(owner, process, address+0x3000, threadContext[:]); err != nil {
		t.Fatal(err)
	}
	thread := hwsRequest(owner, dpa.ThreadObject, 0, 144)
	binary.BigEndian.PutUint32(thread[32:], pid)
	binary.BigEndian.PutUint64(thread[40:], functions["pcc_cmd_chnl_event_handle"])
	binary.BigEndian.PutUint64(thread[48:], address)
	binary.BigEndian.PutUint64(thread[72:], address+0x3000)
	tid := mustCommand(t, m, dpa.CreateObject, thread)
	hostUMEM := steeringRequest(owner, 48+8*8)
	binary.BigEndian.PutUint64(hostUMEM[40:], 8)
	for i := 0; i < 8; i++ {
		binary.BigEndian.PutUint64(hostUMEM[48+i*8:], uint64(0xa0000+i*4096)|3)
	}
	hostMID := mustCommand(t, m, 0xa08, hostUMEM)
	hostKeyInput := registeredKeyInput(owner, pd, hostMID)
	set(hostKeyInput[16:80], "mkc", "len", 32768)
	set(hostKeyInput[16:80], "mkc", "translations_octword_size", 4)
	binary.BigEndian.PutUint32(hostKeyInput[96:], 4)
	hostKey := mustCommand(t, m, 0x200, hostKeyInput)<<8 | 0x77
	var eqn uint64
	for id := range m.eqs {
		eqn = uint64(id)
		break
	}
	hostCQInput := steeringRequest(owner, 280)
	set(hostCQInput[16:80], "cqc", "c_eqn_or_apu_element", eqn)
	set(hostCQInput[16:80], "cqc", "log_cq_size", 2)
	set(hostCQInput[16:80], "cqc", "uar_page", uint64(hostUAR))
	set(hostCQInput[16:80], "cqc", "dbr_addr", 0xb1000)
	binary.BigEndian.PutUint64(hostCQInput[272:], 0xb0000)
	hostCQ := mustCommand(t, m, 0x400, hostCQInput)
	deviceCQInput := steeringRequest(owner, 272)
	deviceCQInput[16] = 3
	set(deviceCQInput[16:80], "cqc", "c_eqn_or_apu_element", uint64(tid))
	binary.BigEndian.PutUint32(deviceCQInput[20:], mid)
	set(deviceCQInput[16:80], "cqc", "log_cq_size", 2)
	set(deviceCQInput[16:80], "cqc", "uar_page", uint64(uarID))
	binary.BigEndian.PutUint64(deviceCQInput[72:], address-base+0x200)
	binary.BigEndian.PutUint64(deviceCQInput[80:], address-base+0x100)
	deviceCQInput[92] = 0x80
	deviceCQ := mustCommand(t, m, 0x400, deviceCQInput)
	deviceQPInput := steeringRequest(owner, 272)
	binary.BigEndian.PutUint32(deviceQPInput[28:], pd)
	binary.BigEndian.PutUint32(deviceQPInput[36:], uarID)
	deviceQPInput[33] = 2 << 3
	deviceQPInput[34] = 2 << 3
	deviceQPInput[196] = 0
	deviceQPInput[232] = 0x10
	deviceQPInput[268] = 0x80
	binary.BigEndian.PutUint32(deviceQPInput[148:], deviceCQ)
	binary.BigEndian.PutUint32(deviceQPInput[180:], deviceCQ)
	binary.BigEndian.PutUint64(deviceQPInput[184:], address-base+0x208)
	binary.BigEndian.PutUint32(deviceQPInput[252:], mid)
	binary.BigEndian.PutUint32(deviceQPInput[264:], mid)
	binary.BigEndian.PutUint64(deviceQPInput[256:], address-base+0x300)
	deviceQP := mustCommand(t, m, 0x500, deviceQPInput)
	hostQPInput := steeringRequest(owner, 272)
	binary.BigEndian.PutUint32(hostQPInput[28:], pd)
	binary.BigEndian.PutUint32(hostQPInput[36:], hostUAR)
	hostQPInput[33] = 2 << 3
	hostQPInput[34] = 2 << 3
	hostQPInput[232] = 0x10
	hostQPInput[268] = 0x80
	binary.BigEndian.PutUint32(hostQPInput[148:], hostCQ)
	binary.BigEndian.PutUint32(hostQPInput[180:], hostCQ)
	binary.BigEndian.PutUint32(hostQPInput[252:], hostMID)
	binary.BigEndian.PutUint32(hostQPInput[264:], hostMID)
	binary.BigEndian.PutUint64(hostQPInput[184:], 16384)
	hostQP := mustCommand(t, m, 0x500, hostQPInput)
	for _, pair := range [][2]uint32{{hostQP, deviceQP}, {deviceQP, hostQP}} {
		for op := uint16(0x502); op <= 0x504; op++ {
			in := steeringRequest(owner, 464)
			binary.BigEndian.PutUint32(in[8:], pair[0])
			switch op {
			case 0x502:
				in[26] = 0x18
				in[85] = 1
			case 0x503:
				in[32] = 0x7e
				in[48] = 0x80
				binary.BigEndian.PutUint32(in[44:], pair[1])
			case 0x504:
				in[56] = 0xa0
				in[138] = 0xe0
			}
			ownerStatus(t, m, op, in, 16, 0)
		}
	}
	keyInput := steeringRequest(owner, 272)
	keyInput[12] = 0x40
	ctx := keyInput[16:80]
	for name, value := range map[string]uint64{"access_mode_4_2": 2, "lr": 1, "lw": 1, "qpn": 0xffffff, "pd": uint64(pd), "mkey_7_0": 0x5a, "start_addr": address, "len": 32768} {
		set(ctx, "mkc", name, value)
	}
	binary.BigEndian.PutUint32(keyInput[100:], mid)
	binary.BigEndian.PutUint64(keyInput[104:], address-base)
	key := mustCommand(t, m, 0x200, keyInput)<<8 | 0x5a
	descriptors := make([]byte, 64)
	for i := 0; i < 4; i++ {
		binary.BigEndian.PutUint32(descriptors[i*16:], 512)
		binary.BigEndian.PutUint32(descriptors[i*16+4:], hostKey)
		binary.BigEndian.PutUint64(descriptors[i*16+8:], 0x100001000+uint64(i*512))
	}
	if err := mem.Write(0xa0000, descriptors); err != nil {
		t.Fatal(err)
	}
	if err := mem.Write(0xa4000, []byte{0, 0, 0, 4}); err != nil {
		t.Fatal(err)
	}
	data := make([]byte, 0x3000)
	for offset, value := range map[int]uint32{8: deviceCQ, 12: 2, 44: 1, 0x34: deviceCQ, 0x58: deviceQP, 0x5c: key, 0x6c: 2, 0xa0: hostQP} {
		binary.LittleEndian.PutUint32(data[offset:], value)
	}
	for offset, value := range map[int]uint64{16: address + 0x100, 24: address + 0x200, 32: address + 0x100, 0x70: address + 0x208, 0x78: address + 0x340, 0x80: address + 0x300, 0x88: address + 0x2000} {
		binary.LittleEndian.PutUint64(data[offset:], value)
	}
	for i := 0; i < 4; i++ {
		data[0x100+i*64+63] = 0xf1
		off := 0x300 + i*16
		binary.BigEndian.PutUint32(data[off:], 512)
		binary.BigEndian.PutUint32(data[off+4:], key)
		binary.BigEndian.PutUint64(data[off+8:], address+0x1000+uint64(i)*512)
	}
	binary.BigEndian.PutUint32(data[0x208:], 4)
	if err := m.dpaProcesses.Write(owner, process, address, data); err != nil {
		t.Fatal(err)
	}
	if got := call("pcc_cmd_chnl_init_global_data_ptr_rpc", address); got != 0 {
		t.Fatal("public channel init", got)
	}
	command, encodeErr := dpa.EncodePCCPortUpdate(0, 0, 300, true)
	if encodeErr != nil {
		t.Fatal(encodeErr)
	}
	if err := mem.Write(0xa2000, command[:]); err != nil {
		t.Fatal(err)
	}
	var wqe [64]byte
	wqe[3] = 0xa
	wqe[11] = 8
	binary.BigEndian.PutUint32(wqe[4:], hostQP<<8|2)
	binary.BigEndian.PutUint32(wqe[16:], 32)
	binary.BigEndian.PutUint32(wqe[20:], hostKey)
	binary.BigEndian.PutUint64(wqe[24:], 0x100002000)
	if err := mem.Write(0xa0040, wqe[:]); err != nil {
		t.Fatal(err)
	}
	if err := mem.Write(0xa4004, []byte{0, 0, 0, 1}); err != nil {
		t.Fatal(err)
	}
	var keyed [32]byte
	if err := m.readOwnedRegisteredMemory(owner, hostKey, 0x100002000, keyed[:]); err != nil || !bytes.Equal(keyed[:], command) {
		t.Fatalf("host keyed command %x err=%v", keyed, err)
	}
	var posted [16]byte
	_ = m.dpaProcesses.Read(owner, process, address+0x300, posted[:])
	t.Logf("posted RQ=%x expected buffer=%x", posted, address+0x1000)
	if err := m.pumpHostLocalSend(hostQP, m.rdmaQPs[hostQP]); err != nil {
		t.Fatal(err)
	}
	var delivered [32]byte
	if err := m.dpaProcesses.Read(owner, process, address+0x1000, delivered[:]); err != nil || !bytes.Equal(delivered[:], command) {
		t.Fatalf("command transfer got=%x want=%x err=%v", delivered, command, err)
	}
	start := hwsRequest(owner, dpa.ThreadObject, tid, 144)
	binary.BigEndian.PutUint64(start[16:], 3)
	binary.BigEndian.PutUint64(start[48:], address)
	binary.BigEndian.PutUint32(start[56:], 0x100)
	ownerStatus(t, m, 0xa01, start, 16, 0)
	if err := m.notifyDPAThread(owner, tid); err != nil {
		t.Fatal(err)
	}
	state := m.dpaThreads[tid].state
	// Execute the public extension selector as a bootstrap call, stopping at
	// its return address before any trap. Restore ordinary entry registers;
	// the runtime retains the selection established by the vendor instructions.
	entry, registers := state.PC, state.X
	state.PC = functions["flexio_dev_outbox_config_uar_extension"]
	state.X[1], state.X[10], state.X[11] = 0x90000000, 0, 0
	for i := 0; i < 100 && state.PC != 0x90000000; i++ {
		if err := m.dpaProcesses.Run(context.Background(), owner, process, state, 1); err != nil {
			t.Fatal(err)
		}
	}
	if state.PC != 0x90000000 || state.X[10] != 0 {
		t.Fatal("public channel UAR bootstrap")
	}
	state.PC, state.X = entry, registers
	for i := 0; i < 100; i++ {
		if err := m.HandleEvents(); err != nil {
			t.Fatal(err)
		}
		if m.cqs[hostCQ].producer >= 2 && m.cqs[deviceCQ].armed {
			break
		}
	}
	var reply [20]byte
	if err := mem.Read(0xa1000, reply[:]); err != nil {
		t.Fatal(err)
	}
	if binary.LittleEndian.Uint32(reply[:]) != 0x8000 || m.cqs[hostCQ].producer != 2 || !m.cqs[deviceCQ].armed {
		deviceCommand, deviceReply, hostEvents := make([]byte, 32), make([]byte, 32), make([]byte, 128)
		_ = m.dpaProcesses.Read(owner, process, address+0x1000, deviceCommand)
		_ = m.dpaProcesses.Read(owner, process, address+0x2000, deviceReply)
		_ = mem.Read(0xb0000, hostEvents)
		t.Logf("device command=%x reply=%x hostCQEs=%x", deviceCommand, deviceReply, hostEvents)
		t.Fatalf("public port command reply=%x hostCQ=%d armed=%v", reply, m.cqs[hostCQ].producer, m.cqs[deviceCQ].armed)
	}
	if got := call("doca_pcc_dev_get_port_speed", 0); got != 300 {
		t.Fatal("public port configuration not applied", got)
	}
	t.Log("public command channel enabled port at 300 Gbps through duplex model queues")
	return hostQP
}
