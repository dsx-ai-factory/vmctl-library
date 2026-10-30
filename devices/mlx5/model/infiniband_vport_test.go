// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/nvidia-dev/vmctl/devices/mlx5/ib/management"
)

func TestInfiniBandVPortContextMatchesSMA(t *testing.T) {
	m, _ := ibFirmwareFixture(t, 0xaabbccdd)
	for _, state := range []byte{management.StateDown, management.StateInit, management.StateActive} {
		if state == management.StateInit {
			m.ib.port.SetLink(true)
		} else if state == management.StateActive {
			ibActivate(t, m, 23)
		}
		for _, selector := range []byte{0, 1} {
			in := make([]byte, 16)
			in[9] = selector
			out := firmware(t, m, 0x762, in, 528)
			ctx := out[16:]
			p := m.ib.port.Snapshot()
			info := m.ib.port.PortInfo()
			if out[0] != 0 || ctx[32] != 0x40 || ctx[33] != 0 || ctx[34] != p.PhysicalState<<4|2 || ctx[35] != state<<4|state {
				t.Fatalf("vport state/capabilities: %x", out[:64])
			}
			if binary.BigEndian.Uint64(ctx[40:48]) != p.SystemGUID || binary.BigEndian.Uint64(ctx[48:56]) != p.PortGUID || binary.BigEndian.Uint64(ctx[56:64]) != p.NodeGUID {
				t.Fatal("vport identity differs from NodeInfo")
			}
			if !bytes.Equal(ctx[64:68], info[20:24]) || binary.BigEndian.Uint32(ctx[68:72]) != 2 || binary.BigEndian.Uint16(ctx[96:98]) != p.LID || binary.BigEndian.Uint16(ctx[100:102]) != p.SMLID || ctx[99] != p.SubnetTimeout || ctx[102] != p.SML<<4 {
				t.Fatal("vport subnet state differs from PortInfo")
			}
			if ctx[98] != info[41]>>4 || !allZero(ctx[104:]) {
				t.Fatal("unexpected init-type, counter, or reserved fields")
			}
		}
	}
}

func TestInfiniBandVPortTablesMatchMADUpdates(t *testing.T) {
	m, _ := ibFirmwareFixture(t, 0xaabbccdd)
	for _, attribute := range []uint16{management.AttrGUIDInfo, management.AttrPKeyTable} {
		mad := make([]byte, management.MADSize)
		mad[0], mad[1], mad[2], mad[3] = 1, 1, 1, management.MethodSet
		binary.BigEndian.PutUint16(mad[16:18], attribute)
		if attribute == management.AttrGUIDInfo {
			binary.BigEndian.PutUint64(mad[64:72], m.ib.port.Snapshot().PortGUID)
			binary.BigEndian.PutUint64(mad[72:80], 0x1122334455667788)
		} else {
			binary.BigEndian.PutUint16(mad[64:66], 0xffff)
			binary.BigEndian.PutUint16(mad[66:68], 0x8123)
		}
		if _, err := m.ib.port.HandleMAD(mad); err != nil {
			t.Fatal(err)
		}
	}
	for _, op := range []uint16{0x764, 0x765} {
		capacity, stride := management.GIDCapacity, 16
		if op == 0x765 {
			capacity, stride = management.PKeyCapacity, 4
		}
		for _, index := range []int{0, 1, capacity - 1, 0xffff} {
			in := make([]byte, 16)
			binary.BigEndian.PutUint16(in[14:16], uint16(index))
			start, count := index, 1
			if index == 0xffff {
				start, count = 0, capacity
			}
			out := firmware(t, m, op, in, 16+count*stride)
			if out[0] != 0 || op == 0x764 && int(binary.BigEndian.Uint16(out[12:14])) != count {
				t.Fatalf("opcode %#x index %d: %x", op, index, out)
			}
			for i := range count {
				if op == 0x764 {
					gid, err := m.ib.port.GID(uint16(start + i))
					if err != nil || !bytes.Equal(out[16+i*stride:16+(i+1)*stride], gid[:]) {
						t.Fatalf("GID %d disagrees with SMA", start+i)
					}
				} else {
					pkey, err := m.ib.port.PKey(uint16(start + i))
					if err != nil || binary.BigEndian.Uint32(out[16+i*stride:20+i*stride]) != uint32(pkey) {
						t.Fatalf("P_Key %d disagrees with SMA", start+i)
					}
				}
			}
		}
	}
}

func TestInfiniBandVPortModificationIsAtomicAndBounded(t *testing.T) {
	m, _ := ibFirmwareFixture(t, 0xaabbccdd)
	in := make([]byte, 528)
	binary.BigEndian.PutUint32(in[16+68:16+72], 2)
	binary.BigEndian.PutUint32(in[16+64:16+68], ^uint32(0))
	if out := firmware(t, m, 0x763, in, 16); out[0] != 0 || !m.ib.port.Snapshot().SMEnabled {
		t.Fatalf("selective SM modification failed: %x", out)
	}
	if out := firmware(t, m, 0x762, make([]byte, 16), 528); binary.BigEndian.Uint32(out[80:84])&2 == 0 {
		t.Fatal("SM modification is missing from query")
	}
	clear(in[16+64 : 16+68])
	for _, offset := range []int{16, 16 + 34, 16 + 48, 16 + 72, 527} {
		before := m.ib.port.Snapshot()
		bad := bytes.Clone(in)
		bad[offset] = 1
		if out := firmware(t, m, 0x763, bad, 16); out[0] != 3 || m.ib.port.Snapshot() != before {
			t.Fatalf("bad field at%d partially modified port: %x", offset, out)
		}
	}
	if out := firmware(t, m, 0x763, in, 16); out[0] != 0 || m.ib.port.Snapshot().SMEnabled {
		t.Fatalf("SM clear failed: %x", out)
	}
}

func TestInfiniBandVPortRejectsMalformedQueries(t *testing.T) {
	m, _ := ibFirmwareFixture(t, 0xaabbccdd)
	for _, test := range []struct {
		op     uint16
		input  int
		output int
		edit   func([]byte)
		status byte
	}{
		{0x762, 15, 528, nil, 0x50},
		{0x762, 16, 527, nil, 0x51},
		{0x762, 16, 528, func(in []byte) { in[8] = 0x80 }, 3},
		{0x762, 16, 528, func(in []byte) { in[9] = 2 }, 3},
		{0x762, 16, 528, func(in []byte) { in[11] = 1 }, 3},
		{0x762, 16, 528, func(in []byte) { in[7] = 1 }, 3},
		{0x764, 16, 32, func(in []byte) { in[15] = management.GIDCapacity }, 3},
		{0x765, 16, 20, func(in []byte) { in[15] = management.PKeyCapacity }, 3},
		{0x764, 16, 32, func(in []byte) { in[14], in[15] = 255, 255 }, 0x51},
		{0x765, 16, 20, func(in []byte) { in[14], in[15] = 255, 255 }, 0x51},
	} {
		in := make([]byte, test.input)
		if test.edit != nil {
			test.edit(in)
		}
		before := m.ib.port.Snapshot()
		if out := firmware(t, m, test.op, in, test.output); out[0] != test.status || m.ib.port.Snapshot() != before {
			t.Fatalf("opcode %#x: status=%d want%d", test.op, out[0], test.status)
		}
	}
	m.initialized = false
	if out := firmware(t, m, 0x762, make([]byte, 16), 528); out[0] != 4 {
		t.Fatal("query succeeded before HCA initialization")
	}
}
