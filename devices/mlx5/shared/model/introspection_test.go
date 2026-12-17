//go:build !connectx9

// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/binary"
	"errors"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/introspection"
	"testing"
)

type testIntrospection struct {
	ready, pending, fail bool
	reads                int
}

func (b *testIntrospection) IntrospectionReady() bool { return b.ready }
func (b *testIntrospection) ReadIntrospection(a uint64, d []byte) error {
	b.reads++
	if b.pending {
		return introspection.ErrPending
	}
	if b.fail {
		return introspection.ErrUnavailable
	}
	for i := range d {
		d[i] = byte(a + uint64(i))
	}
	return nil
}
func TestIntrospectionOwnedDestinationAndCapability(t *testing.T) {
	m, mem, uid, _, sq, key, _, _ := counterASOFixture(t)
	if m.general2Caps()[18]&0x40 != 0 {
		t.Fatal("unbacked introspection advertised")
	}
	m.embedded, m.eswitchManager = true, true
	backend := &testIntrospection{ready: true, pending: true}
	m.ConfigureIntrospection(backend)
	if m.introspectionKey()>>8 <= m.mkeyBudget().Total {
		t.Fatal("introspection key overlaps allocatable key namespace")
	}
	caps := m.general2Caps()
	if caps[18]&0x40 == 0 || binary.BigEndian.Uint32(caps[40:44]) != m.introspectionKey() {
		t.Fatal("missing key capability")
	}
	pd := get32(m.objects[resourceKey{0x904, sq}].context[48:], "wq", "pd")
	dst := mem.data[0x60300:0x60310]
	copy(dst, bytes.Repeat([]byte{0xcc}, 16))
	if err := m.readIntrospectionInto(uid, pd, key, 0x100000300, 23, 16); !errors.Is(err, introspection.ErrPending) {
		t.Fatal(err)
	}
	if !bytes.Equal(dst, bytes.Repeat([]byte{0xcc}, 16)) {
		t.Fatal("pending read changed destination")
	}
	backend.pending = false
	qp := &rdmaQP{dpaOwner: uid}
	qpSet(qp.context[:], 0x28, 24, uint64(pd))
	copyQueue := m.newHostCopyQueue(1, qp, dmaRing{})
	if err := copyQueue.RDMA(false, key, 0x100000300, m.introspectionKey(), 23, 16); err == nil {
		t.Fatal("write to host introspection key accepted")
	}
	beforeRaw := backend.reads
	if err := copyQueue.RDMA(true, key, 0x100000300, m.introspectionKey(), 23, 16); err == nil || backend.reads != beforeRaw {
		t.Fatal("raw target bypassed crossing-key range")
	}
	crossing := retryCrossingKey(t, m, uid, pd)
	if err := copyQueue.RDMA(true, key, 0x100000300, crossing, 23, 16); err != nil {
		t.Fatal(err)
	}
	for i, v := range dst {
		if v != byte(23+i) {
			t.Fatal("wrong data")
		}
	}
	before := backend.reads
	for _, owner := range []uint16{0, uid + 99} {
		if err := m.readIntrospectionInto(owner, pd, key, 0x100000300, 23, 16); err == nil {
			t.Fatal("foreign destination allowed")
		}
	}
	if backend.reads != before {
		t.Fatal("foreign destination triggered host read")
	}
	m.remoteVFNumber = 1
	if m.general2Caps()[18]&0x40 != 0 {
		t.Fatal("VF view inherited PF introspection key")
	}
	m.remoteVFNumber = 0
	backend.ready = false
	if m.general2Caps()[18]&0x40 != 0 {
		t.Fatal("disconnected key advertised")
	}
	if err := m.readIntrospectionInto(uid, pd, key, 0x100000300, 23, 16); err == nil {
		t.Fatal("disconnected read allowed")
	}
	m.embedded = false
	backend.ready = true
	if m.general2Caps()[18]&0x40 != 0 {
		t.Fatal("host gained DPU introspection authority")
	}
}
