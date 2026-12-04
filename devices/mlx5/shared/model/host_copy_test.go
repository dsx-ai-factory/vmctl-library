// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"testing"
)

func TestHostCopyQPExecution(t *testing.T) {
	m, mem, uid, uar, sq, key, _, mid := counterASOFixture(t)
	pd := get32(m.objects[resourceKey{0x904, sq}].context[48:], "wq", "pd")
	cq := get32(m.objects[resourceKey{0x904, sq}].context, "sqc", "cqn")
	create := steeringRequest(uid, 272)
	binary.BigEndian.PutUint32(create[28:], pd)
	binary.BigEndian.PutUint32(create[36:], uar)
	create[34] = 2 << 3
	create[196] = 3
	create[232] = 0x10
	create[268] = 0x80
	binary.BigEndian.PutUint32(create[148:], cq)
	binary.BigEndian.PutUint32(create[252:], mid)
	binary.BigEndian.PutUint32(create[264:], mid)
	binary.BigEndian.PutUint64(create[184:], 4096)
	id := mustCommand(t, m, 0x500, create)
	for op := uint16(0x502); op <= 0x504; op++ {
		in := steeringRequest(uid, 464)
		binary.BigEndian.PutUint32(in[8:], id)
		switch op {
		case 0x502:
			in[26] = 0x18
		case 0x503:
			in[32] = 0x7e
			binary.BigEndian.PutUint32(in[44:], id)
			in[48] = 0x80
			in[172] = 0x12
		case 0x504:
			in[56] = 0xa0
			in[138] = 0xe0
		}
		ownerStatus(t, m, op, in, 16, 0)
	}
	w := mem.data[0x60000:0x60040]
	clear(w)
	binary.BigEndian.PutUint32(w, 1<<24|0x32)
	binary.BigEndian.PutUint32(w[4:], id<<8|4)
	w[11] = 8
	binary.BigEndian.PutUint32(w[32:], 4)
	binary.BigEndian.PutUint32(w[36:], key)
	binary.BigEndian.PutUint64(w[40:], 0x100000300)
	binary.BigEndian.PutUint32(w[48:], 4)
	binary.BigEndian.PutUint32(w[52:], key)
	binary.BigEndian.PutUint64(w[56:], 0x100000308)
	copy(mem.data[0x60300:], "copy")
	binary.BigEndian.PutUint32(mem.data[0x64004:], 1)
	notifier := &eventCount{}
	m.SetNotifier(notifier)
	m.ringSQ(uar+100, id)
	if notifier.calls.Load() != 0 {
		t.Fatal("foreign doorbell")
	}
	m.ringSQ(uar, id)
	if notifier.calls.Load() != 1 {
		t.Fatal("copy doorbell did not wake dispatcher")
	}
	if err := m.pumpRDMA(); err != nil {
		t.Fatal(err)
	}
	if string(mem.data[0x60308:0x6030c]) != "copy" || m.cqs[cq].producer != 1 || mem.data[0x40038] != 0x32 || mem.data[0x4003f] != 0 {
		t.Fatal("copy/completion", mem.data[0x40030:0x40040])
	}
	copy(mem.data[0x60300:], "next")
	if err := m.pumpRDMA(); err != nil || string(mem.data[0x60308:0x6030c]) != "copy" || m.cqs[cq].producer != 1 {
		t.Fatal("duplicate copy", err)
	}
	// Malformed user work completes as a queue error rather than failing the VM.
	bad := mem.data[0x60040:0x60080]
	clear(bad)
	bad[3] = 0xff
	binary.BigEndian.PutUint32(mem.data[0x64004:], 2)
	if err := m.pumpRDMA(); err != nil {
		t.Fatalf("guest work escaped the queue boundary: %v", err)
	}
	if !m.rdmaQPs[id].retired || m.cqs[cq].producer != 2 || mem.data[0x4007f]&0xf0 != 0xd0 {
		t.Fatal("missing local queue error completion")
	}
	if err := m.pumpRDMA(); err != nil || m.cqs[cq].producer != 2 {
		t.Fatal("repeated error completion", err)
	}

}
