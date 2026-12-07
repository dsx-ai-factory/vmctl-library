// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestHostReceiveQPBackingLifecycle(t *testing.T) {
	for _, receive := range []bool{true, false} {
		t.Run(map[bool]string{true: "receive", false: "send"}[receive], func(t *testing.T) {
			m, mem, uid, uar, sq, _, _, mid := counterASOFixture(t)
			pd := get32(m.objects[resourceKey{0x904, sq}].context[48:], "wq", "pd")
			cq := get32(m.objects[resourceKey{0x904, sq}].context, "sqc", "cqn")
			create := steeringRequest(uid, 272)
			binary.BigEndian.PutUint32(create[28:], pd)
			binary.BigEndian.PutUint32(create[36:], uar)
			create[33] = 2 << 3
			create[34] = 0x80
			if !receive {
				create[33] = 0
				create[34] = 2 << 3
				create[196] = 3
			}
			create[232] = 0x10
			create[268] = 0x80
			binary.BigEndian.PutUint32(create[148:], cq)
			if receive {
				binary.BigEndian.PutUint32(create[180:], cq)
			}
			binary.BigEndian.PutUint32(create[252:], mid)
			binary.BigEndian.PutUint32(create[264:], mid)
			binary.BigEndian.PutUint64(create[184:], 4096)
			foreignCreate := bytes.Clone(create)
			binary.BigEndian.PutUint16(foreignCreate[2:], steeringUID(t, m))
			ownerStatus(t, m, 0x500, foreignCreate, 16, 5)
			qpn := mustCommand(t, m, 0x500, create)
			qp := m.rdmaQPs[qpn]
			if qp.ring.LogStride != map[bool]uint{true: 4, false: 6}[receive] {
				t.Fatal("wrong WQE geometry")
			}
			if qp.hostRingUMEM != mid || qp.hostDoorbellUMEM != mid || qp.dpaOwner != uid || qp.state != 0 {
				t.Fatal("bad host QP resource")
			}
			marker := []byte{1, 2, 3, 4}
			if err := mem.Write(0x60000, marker); err != nil {
				t.Fatal(err)
			}
			got := make([]byte, 4)
			if err := qp.ring.Transfer(mem, 0, got, false); err != nil || !bytes.Equal(got, marker) {
				t.Fatal(got, err)
			}
			if qp.dpaDoorbell != 0x64000 {
				t.Fatal("bad UMEM doorbell", qp.dpaDoorbell)
			}
			for _, item := range []struct {
				op uint16
				id uint32
			}{{0xa0a, mid}, {0x401, cq}, {0x803, uar}, {0x801, pd}} {
				in := steeringRequest(uid, 16)
				binary.BigEndian.PutUint32(in[8:], item.id)
				ownerStatus(t, m, item.op, in, 16, 6)
			}
			op := steeringRequest(uid, 16)
			binary.BigEndian.PutUint32(op[8:], qpn)
			foreign := bytes.Clone(op)
			binary.BigEndian.PutUint16(foreign[2:], steeringUID(t, m))
			ownerStatus(t, m, 0x501, foreign, 16, 5)
			ownerStatus(t, m, 0x50d, op, 272, 0)
			ownerStatus(t, m, 0x502, op, 16, 0x50)
			bad := bytes.Clone(create)
			binary.BigEndian.PutUint64(bad[256:], 8192)
			ownerStatus(t, m, 0x500, bad, 16, 3)
			ownerStatus(t, m, 0x501, op, 16, 0)
			ownerStatus(t, m, 0x50d, op, 272, 5)
		})
	}
}

func TestExtendedDMASendQP(t *testing.T) {
	m, _, uid, uar, sq, _, _, mid := counterASOFixture(t)
	pd := get32(m.objects[resourceKey{0x904, sq}].context[48:], "wq", "pd")
	cq := get32(m.objects[resourceKey{0x904, sq}].context, "sqc", "cqn")
	in := steeringRequest(uid, 464)
	in[26] = 0x18
	in[34] = 2 << 3
	in[35] = 0x40
	in[196] = 3
	in[232] = 0x10
	in[268] = 0x80
	for off, value := range map[int]uint32{28: pd, 36: uar, 148: cq, 252: mid, 264: mid} {
		binary.BigEndian.PutUint32(in[off:], value)
	}
	binary.BigEndian.PutUint64(in[184:], 4096)
	id := mustCommand(t, m, 0x500, in)
	q := m.rdmaQPs[id]
	if q == nil || q.hostEndpoint || q.ring.LogSize != 2 || q.dpaOwner != uid || q.context[11] != 0x40 {
		t.Fatal("incorrect extended DMA queue")
	}
	in[272] = 1
	if out := firmware(t, m, 0x500, in, 16); out[0] != 3 {
		t.Fatal("unknown extension accepted")
	}
	in[272] = 0
	binary.BigEndian.PutUint16(in[2:], steeringUID(t, m))
	if out := firmware(t, m, 0x500, in, 16); out[0] != 5 {
		t.Fatal("foreign queue resources accepted")
	}
}
