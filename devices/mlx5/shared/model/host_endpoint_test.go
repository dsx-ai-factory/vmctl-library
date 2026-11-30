// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"testing"
)

func TestHostEndpointOwnershipAndNoQueues(t *testing.T) {
	m, _, uid, uar, sq, _, _, mid := counterASOFixture(t)
	pd := get32(m.objects[resourceKey{0x904, sq}].context[48:], "wq", "pd")
	in := steeringRequest(uid, 464)
	in[26] = 0x18
	in[34] = 0x80
	in[196] = 3
	in[232] = 0x10
	in[268] = 0x80
	binary.BigEndian.PutUint32(in[28:], pd)
	binary.BigEndian.PutUint32(in[36:], uar)
	binary.BigEndian.PutUint32(in[252:], mid)
	binary.BigEndian.PutUint32(in[264:], mid)
	bad := append([]byte(nil), in...)
	bad[463] = 1
	ownerStatus(t, m, 0x500, bad, 16, 2)
	binary.BigEndian.PutUint16(in[2:], steeringUID(t, m))
	ownerStatus(t, m, 0x500, in, 16, 5)
	binary.BigEndian.PutUint16(in[2:], uid)
	id := mustCommand(t, m, 0x500, in)
	q := m.rdmaQPs[id]
	if q.dpaOwner != uid || !q.hostEndpoint || q.localRQ != nil || len(q.ring.Pages) != 0 {
		t.Fatal("endpoint acquired invented queue")
	}
	// A peer may connect, but SEND without a posted RQ remains an error.
	q.state = 3
	if err := m.deliverLocalReceive(uid, id, 9, []byte("data")); err == nil {
		t.Fatal("endpoint accepted SEND")
	}
	m.ringSQ(uar, id)
	if q.localSend != nil || q.localCopy != nil {
		t.Fatal("endpoint acquired send engine")
	}
	for _, item := range []struct {
		op uint16
		id uint32
	}{{0xa0a, mid}, {0x803, uar}, {0x801, pd}} {
		request := steeringRequest(uid, 16)
		binary.BigEndian.PutUint32(request[8:], item.id)
		ownerStatus(t, m, item.op, request, 16, 6)
	}
	del := steeringRequest(uid, 16)
	binary.BigEndian.PutUint32(del[8:], id)
	ownerStatus(t, m, 0x501, del, 16, 0)
}
