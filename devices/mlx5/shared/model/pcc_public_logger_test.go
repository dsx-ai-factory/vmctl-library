// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func testPublicPCCLogger(t *testing.T, m *Model, mem *memory, owner uint16, pid, uarID, hostUAR, pd uint32, allocate func(uint64) uint64, call func(string, uint64) uint64) uint32 {
	t.Helper()
	process := m.dpaProcessIDs[pid]
	mid, base, _, err := m.dpaProcesses.DUMEM(owner, process)
	if err != nil {
		t.Fatal(err)
	}
	address := allocate(32768)
	hostUMEM := steeringRequest(owner, 48+8*8)
	binary.BigEndian.PutUint64(hostUMEM[40:], 8)
	for i := 0; i < 8; i++ {
		binary.BigEndian.PutUint64(hostUMEM[48+i*8:], uint64(0x80000+i*4096)|3)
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
	set(hostCQInput[16:80], "cqc", "log_cq_size", 4)
	set(hostCQInput[16:80], "cqc", "uar_page", uint64(hostUAR))
	set(hostCQInput[16:80], "cqc", "dbr_addr", 0x91000)
	binary.BigEndian.PutUint64(hostCQInput[272:], 0x90000)
	hostCQ := mustCommand(t, m, 0x400, hostCQInput)
	deviceCQInput := steeringRequest(owner, 272)
	deviceCQInput[16] = 2
	set(deviceCQInput[16:80], "cqc", "c_eqn_or_apu_element", eqn)
	binary.BigEndian.PutUint32(deviceCQInput[20:], mid)
	set(deviceCQInput[16:80], "cqc", "log_cq_size", 4)
	set(deviceCQInput[16:80], "cqc", "uar_page", uint64(uarID))
	binary.BigEndian.PutUint64(deviceCQInput[72:], address-base+0x800)
	binary.BigEndian.PutUint64(deviceCQInput[80:], address-base+0x1000)
	deviceCQInput[92] = 0x80
	deviceCQ := mustCommand(t, m, 0x400, deviceCQInput)
	deviceQPInput := steeringRequest(owner, 272)
	binary.BigEndian.PutUint32(deviceQPInput[28:], pd)
	binary.BigEndian.PutUint32(deviceQPInput[36:], uarID)
	deviceQPInput[34] = 4 << 3
	deviceQPInput[196] = 3
	deviceQPInput[232] = 0x10
	deviceQPInput[268] = 0x80
	binary.BigEndian.PutUint32(deviceQPInput[148:], deviceCQ)
	binary.BigEndian.PutUint32(deviceQPInput[180:], deviceCQ)
	binary.BigEndian.PutUint64(deviceQPInput[184:], address-base+0x900)
	binary.BigEndian.PutUint32(deviceQPInput[252:], mid)
	binary.BigEndian.PutUint32(deviceQPInput[264:], mid)
	binary.BigEndian.PutUint64(deviceQPInput[256:], address-base+0x2000)
	deviceQP := mustCommand(t, m, 0x500, deviceQPInput)
	hostQPInput := steeringRequest(owner, 272)
	binary.BigEndian.PutUint32(hostQPInput[28:], pd)
	binary.BigEndian.PutUint32(hostQPInput[36:], hostUAR)
	hostQPInput[33] = 4 << 3
	hostQPInput[34] = 0x80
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
	descriptors := make([]byte, 256)
	for i := 0; i < 16; i++ {
		binary.BigEndian.PutUint32(descriptors[i*16:], 512)
		binary.BigEndian.PutUint32(descriptors[i*16+4:], hostKey)
		binary.BigEndian.PutUint64(descriptors[i*16+8:], 0x100001000+uint64(i*512))
	}
	if err := mem.Write(0x80000, descriptors); err != nil {
		t.Fatal(err)
	}
	if err := mem.Write(0x84000, []byte{0, 0, 0, 16}); err != nil {
		t.Fatal(err)
	}
	stream := make([]byte, 0x2000)
	binary.LittleEndian.PutUint32(stream, deviceQP)
	binary.LittleEndian.PutUint32(stream[4:], deviceCQ)
	binary.LittleEndian.PutUint32(stream[8:], key)
	stream[0x10] = 4
	stream[0x11] = 4
	stream[0x12] = 9
	stream[0x18] = 11
	for offset, ptr := range map[int]uint64{0x28: address + 0x2000, 0x30: address + 0x4000, 0x38: address + 0x800, 0x40: address + 0x1000, 0x48: address + 0x100, 0x50: address + 0x200, 0x58: address + 0x400, 0x60: address + 0x300} {
		binary.LittleEndian.PutUint64(stream[offset:], ptr)
	}
	for i := 0; i < 16; i++ {
		stream[0x1000+i*64+63] = 0xf1
	}
	if err := m.dpaProcesses.Write(owner, process, address, stream); err != nil {
		t.Fatal(err)
	}
	if got := call("rpc_msg_stream_cfg", address); got != 0 {
		t.Fatal("public logger setup", got)
	}
	call("doca_pcc_dev_user_init", allocate(4096))
	if err := m.HandleEvents(); err != nil {
		t.Fatal(err)
	}
	if m.cqs[hostCQ].producer == 0 || m.cqs[hostCQ].producer != m.cqs[deviceCQ].producer {
		t.Fatal("missing actual logger completions", m.cqs[hostCQ].producer, m.cqs[deviceCQ].producer)
	}
	message := make([]byte, 512)
	if err := mem.Read(0x81000, message); err != nil || bytes.Equal(message, make([]byte, 512)) {
		t.Fatal("logger payload missing", err)
	}
	var completion [64]byte
	if err := mem.Read(0x90000, completion[:]); err != nil {
		t.Fatal(err)
	}
	if completion[63]>>4 != 2 || binary.BigEndian.Uint32(completion[44:]) == 0 || binary.BigEndian.Uint32(completion[44:]) > 512 {
		t.Fatal("invalid logger receive completion", completion)
	}
	length := int(binary.BigEndian.Uint32(completion[44:]))
	deviceMessage := make([]byte, length)
	if err := m.dpaProcesses.Read(owner, process, address+0x4000, deviceMessage); err != nil || !bytes.Equal(message[:length], deviceMessage) {
		t.Fatal("logger received bytes differ from vendor buffer", err)
	}
	t.Logf("delivered %d public initialization log messages", m.cqs[hostCQ].producer)
	return hostCQ
}
