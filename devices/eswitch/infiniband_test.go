// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package eswitch

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"testing"

	"github.com/nvidia-dev/vmctl/devices/mlx5/ib/management"
	"github.com/nvidia-dev/vmctl/devices/mlx5/ib/transport"
	"github.com/nvidia-dev/vmctl/pkg/device"
)

type ibTestCable struct {
	peer     *ibTestCable
	rx       [][]byte
	up, full bool
}

func (l *ibTestCable) Poll() error     { return nil }
func (l *ibTestCable) Connected() bool { return l.up }
func (l *ibTestCable) Reset()          { l.rx = nil }
func (l *ibTestCable) Transmit(b []byte) device.SendResult {
	if !l.up {
		return device.SendDisconnected
	}
	if l.full {
		return device.SendFull
	}
	l.peer.rx = append(l.peer.rx, bytes.Clone(b))
	return device.SendQueued
}
func (l *ibTestCable) Receive() ([]byte, bool) {
	if len(l.rx) == 0 {
		return nil, false
	}
	b := l.rx[0]
	l.rx = l.rx[1:]
	return b, true
}

func ibFirmwareFixture(t *testing.T, guid uint64) (*Engine, *memory) {
	t.Helper()
	mem := &memory{data: make([]byte, 1<<20), failRead: ^uint64(0), failWrite: ^uint64(0)}
	m, err := NewInfiniBand(mem, management.Config{NodeGUID: guid, PortGUID: guid + 1, DeviceID: 0x1017})
	if err != nil {
		t.Fatal(err)
	}
	ibInitializeFirmwareFixture(t, m)
	return m, mem
}

// Reuse the same model when testing a driver's resource initialization after
// function reset. The device attachment and board identity must survive it.
func ibInitializeFirmwareFixture(t *testing.T, m *Engine) {
	t.Helper()
	eq := createTestEQ(t, m)
	mustCommand(t, m, 0x800, make([]byte, 16))
	key := make([]byte, 272)
	for name, v := range map[string]uint64{"pd": 1, "qpn": 0xffffff, "lr": 1, "lw": 1, "rr": 1, "rw": 1, "length64": 1, "mkey_7_0": 0x44} {
		set(key[16:80], "mkc", name, v)
	}
	mustCommand(t, m, 0x200, key)
	for i := 0; i < 2; i++ {
		in := make([]byte, 280)
		for name, v := range map[string]uint64{"log_cq_size": 4, "uar_page": 2, "c_eqn_or_apu_element": uint64(eq), "dbr_addr": uint64(0x30000 + i*8)} {
			set(in[16:80], "cqc", name, v)
		}
		binary.BigEndian.PutUint64(in[272:], uint64(0x40000+i*4096))
		mustCommand(t, m, 0x400, in)
	}
}

// Byte-level QPC fixture, independent of ibQPFields: 8 receive descriptors,
// 8 send basic blocks, one shared page, separate send/receive CQs.
func ibCreateQP(t *testing.T, m *Engine, st byte, noRQ bool) uint32 {
	t.Helper()
	in := make([]byte, 280)
	c := in[24:256]
	c[1] = st
	c[7] = 1
	c[9] = 3 << 3
	c[10] = 3 << 3
	c[15] = 2
	c[127] = 1
	c[159] = 2
	binary.BigEndian.PutUint64(c[160:168], 0x30010)
	if noRQ {
		c[172] = 3
	}
	binary.BigEndian.PutUint64(in[272:], 0x50000)
	return mustCommand(t, m, 0x500, in)
}

func ibModify(t *testing.T, m *Engine, qpn uint32, op uint16, edit func([]byte)) {
	t.Helper()
	in := make([]byte, 272)
	binary.BigEndian.PutUint32(in[8:12], qpn)
	if edit != nil {
		edit(in[24:256])
	}
	mustCommand(t, m, op, in)
}

func ibReadyQP(t *testing.T, m *Engine, qpn, remote uint32, lid uint16) {
	ibModify(t, m, qpn, 0x502, func(c []byte) {
		c[8] = 5 << 5
		c[61] = 1
		c[146] = 0xc0
		binary.BigEndian.PutUint32(c[168:], 0x11111111)
	})
	// Stock mlx5_ib sends optional access flags (0xe), without the optional
	// primary-path bit: the path itself is mandatory for RC INIT->RTR.
	in := make([]byte, 272)
	binary.BigEndian.PutUint32(in[8:], qpn)
	binary.BigEndian.PutUint32(in[16:], 0xe)
	c := in[24:256]
	c[8] = 5 << 5
	c[61] = 1
	c[146] = 0xc0
	binary.BigEndian.PutUint32(c[20:], remote)
	binary.BigEndian.PutUint16(c[30:], lid)
	mustCommand(t, m, 0x503, in)
	ibModify(t, m, qpn, 0x504, func(c []byte) { c[113] = 7; c[114] = 7 << 5; c[32] = 20 << 3 })
}

func ibActivate(t *testing.T, m *Engine, lid uint16) {
	t.Helper()
	for _, state := range []byte{management.StateArmed, management.StateActive} {
		in := make([]byte, 272)
		in[11] = 1
		mad := in[16:]
		mad[0] = 1
		mad[1] = 1
		mad[2] = 1
		mad[3] = 2
		binary.BigEndian.PutUint16(mad[16:], management.AttrPortInfo)
		info := m.ib.port.PortInfo()
		copy(mad[64:128], info[:])
		binary.BigEndian.PutUint16(mad[80:], lid)
		binary.BigEndian.PutUint16(mad[82:], 1)
		mad[96] = state
		out := firmware(t, m, 0x50d, in, 272)
		if out[0] != 0 || binary.BigEndian.Uint16(out[20:22]) != 0 {
			t.Fatalf("activate: %x", out)
		}
	}
}

func ibPair(t *testing.T, st byte) (*Engine, *memory, *Engine, *memory, uint32, uint32) {
	t.Helper()
	a, am := ibFirmwareFixture(t, 0x100)
	b, bm := ibFirmwareFixture(t, 0x200)
	al, bl := &ibTestCable{up: true}, &ibTestCable{up: true}
	al.peer = bl
	bl.peer = al
	a.SetInfiniBandLink(al)
	b.SetInfiniBandLink(bl)
	if err := a.HandleEvents(); err != nil {
		t.Fatal(err)
	}
	if err := b.HandleEvents(); err != nil {
		t.Fatal(err)
	}
	ibActivate(t, a, 1)
	ibActivate(t, b, 2)
	aq, bq := ibCreateQP(t, a, st, false), ibCreateQP(t, b, st, false)
	ibReadyQP(t, a, aq, bq, 2)
	ibReadyQP(t, b, bq, aq, 1)
	return a, am, b, bm, aq, bq
}

func ibPump(t *testing.T, a, b *Engine) {
	t.Helper()
	for i := 0; i < 32; i++ {
		if err := a.HandleEvents(); err != nil {
			t.Fatal(err)
		}
		if err := b.HandleEvents(); err != nil {
			t.Fatal(err)
		}
	}
}

func ibSGE(data []byte, address uint64, size uint32) {
	binary.BigEndian.PutUint32(data, size)
	binary.BigEndian.PutUint32(data[4:], 0x144)
	binary.BigEndian.PutUint64(data[8:], address)
}

func TestInfiniBandGuestRCOperations(t *testing.T) {
	for _, op := range []byte{0xa, 8, 0x10} {
		t.Run(fmt.Sprintf("opcode_%02x", op), func(t *testing.T) {
			a, am, b, bm, aq, _ := ibPair(t, 0)
			payload := bytes.Repeat([]byte{0x5a}, 8193)
			copy(am.data[0x60000:], payload)
			if op == 0x10 {
				copy(bm.data[0x70000:], payload)
				clear(am.data[0x60000 : 0x60000+len(payload)])
			}
			ibSGE(bm.data[0x50000:], 0x70000, uint32(len(payload)))
			binary.BigEndian.PutUint32(bm.data[0x30010:], 1)
			w := am.data[0x50080:0x500c0]
			w[3] = op
			w[11] = 8
			ds := uint32(2)
			off := 16
			if op != 0xa {
				ds = 3
				off = 32
				binary.BigEndian.PutUint64(w[16:], 0x70000)
				binary.BigEndian.PutUint32(w[24:], 0x144)
			}
			binary.BigEndian.PutUint32(w[4:], aq<<8|ds)
			ibSGE(w[off:], 0x60000, uint32(len(payload)))
			binary.BigEndian.PutUint32(am.data[0x30014:], 1)
			a.ringSQ(2, aq)
			ibPump(t, a, b)
			if a.cqs[1].producer != 1 || am.data[0x4003f] != 0 {
				t.Fatalf("send CQ producer=%d cqe=%x", a.cqs[1].producer, am.data[0x40000:0x40040])
			}
			got := bm.data[0x70000 : 0x70000+len(payload)]
			if op == 0x10 {
				got = am.data[0x60000 : 0x60000+len(payload)]
			}
			if !bytes.Equal(got, payload) {
				t.Fatal("payload mismatch")
			}
			if op == 0xa && (b.cqs[2].producer != 1 || bm.data[0x4103f] != 0x20 || binary.BigEndian.Uint32(bm.data[0x4102c:]) != uint32(len(payload))) {
				t.Fatal("receive CQE mismatch")
			}
		})
	}
}

func TestInfiniBandGuestUDReserveAndQKey(t *testing.T) {
	for _, valid := range []bool{true, false} {
		t.Run(fmt.Sprint(valid), func(t *testing.T) {
			a, am, b, bm, aq, bq := ibPair(t, 2)
			payload := []byte("datagram over the virtual IB cable")
			copy(am.data[0x60000:], payload)
			for i := 0; i < 40; i++ {
				bm.data[0x70000+i] = 0xa5
			}
			ibSGE(bm.data[0x50000:], 0x70000, uint32(40+len(payload)))
			binary.BigEndian.PutUint32(bm.data[0x30010:], 1)
			w := am.data[0x50080:0x50100]
			w[3] = 0xa
			w[11] = 8
			binary.BigEndian.PutUint32(w[4:], aq<<8|5)
			key := uint32(0x11111111)
			if !valid {
				key++
			}
			binary.BigEndian.PutUint32(w[16:], key)
			binary.BigEndian.PutUint32(w[24:], bq)
			binary.BigEndian.PutUint16(w[30:], 2)
			ibSGE(w[64:], 0x60000, uint32(len(payload)))
			binary.BigEndian.PutUint32(am.data[0x30014:], 2)
			a.ringSQ(2, aq)
			ibPump(t, a, b)
			if a.cqs[1].producer != 1 {
				t.Fatal("UD send did not complete")
			}
			if !bytes.Equal(bm.data[0x70000:0x70028], bytes.Repeat([]byte{0xa5}, 40)) {
				t.Fatal("UD overwrote reserved GRH")
			}
			if valid {
				if b.cqs[2].producer != 1 || !bytes.Equal(bm.data[0x70028:0x70028+len(payload)], payload) || binary.BigEndian.Uint32(bm.data[0x4102c:]) != uint32(40+len(payload)) {
					t.Fatal("UD receive/CQE mismatch")
				}
			} else if b.cqs[2].producer != 0 || !allZero(bm.data[0x70028:0x70028+len(payload)]) {
				t.Fatal("wrong Q_Key delivered data")
			}
		})
	}
}

func TestInfiniBandRemoteProtectionDoesNotWrite(t *testing.T) {
	a, am, b, bm, aq, _ := ibPair(t, 0)
	copy(am.data[0x60000:], []byte("must not reach remote memory"))
	w := am.data[0x50080:0x500c0]
	w[3] = 8
	w[11] = 8
	binary.BigEndian.PutUint32(w[4:], aq<<8|3)
	binary.BigEndian.PutUint64(w[16:], 0x70000)
	binary.BigEndian.PutUint32(w[24:], 0x145)
	ibSGE(w[32:], 0x60000, 28)
	binary.BigEndian.PutUint32(am.data[0x30014:], 1)
	a.ringSQ(2, aq)
	ibPump(t, a, b)
	if !allZero(bm.data[0x70000:0x70040]) {
		t.Fatal("bad rkey modified guest memory")
	}
	if a.cqs[1].producer != 1 || am.data[0x4003f] != 0xd0 || am.data[0x40037] != 0x13 {
		t.Fatalf("remote protection CQE=%x", am.data[0x40000:0x40040])
	}
	if err := (infiniBandMemory{b}).Validate(2, 0x144, 0x70000, 1, transport.RemoteRead); err == nil {
		t.Fatal("cross-PD access accepted")
	}
}

func TestInfiniBandMKeyAndQPIndexesAreRetired(t *testing.T) {
	m, _ := ibFirmwareFixture(t, 0x100)
	q := ibCreateQP(t, m, 0, false)
	in := make([]byte, 16)
	binary.BigEndian.PutUint32(in[8:], q)
	mustCommand(t, m, 0x501, in)
	if next := ibCreateQP(t, m, 0, false); next == q {
		t.Fatal("reused retired QPN")
	}
	key := bytes.Clone(m.mkeys[1])
	in = make([]byte, 16)
	in[11] = 1
	mustCommand(t, m, 0x202, in)
	in = make([]byte, 272)
	copy(in[16:80], key)
	if next := mustCommand(t, m, 0x200, in); next == 1 {
		t.Fatal("reused retired MKey index")
	}
	if err := (infiniBandMemory{m}).Validate(1, 0x144, 0x60000, 1, transport.RemoteWrite); err == nil {
		t.Fatal("retired key still usable")
	}
}

func TestInfiniBandZeroLengthRQAndTransitionValidation(t *testing.T) {
	m, _ := ibFirmwareFixture(t, 0x100)
	q := ibCreateQP(t, m, 0, true)
	if !m.ib.qps[q].noRQ || m.ib.qps[q].sq.baseOffset != 0 {
		t.Fatal("zero RQ shifted SQ DMA")
	}
	in := make([]byte, 272)
	binary.BigEndian.PutUint32(in[8:], q)
	if out := firmware(t, m, 0x504, in, 16); out[0] == 0 {
		t.Fatal("accepted RESET to RTS")
	}
	if c, err := m.ib.engine.QP(q); err != nil || c.State != transport.Reset {
		t.Fatal("invalid transition mutated QP")
	}
}

func TestInfiniBandPortMTUReductionRetiresOversizedPaths(t *testing.T) {
	a, _, _, _, aq, _ := ibPair(t, 0)
	in := make([]byte, 272)
	in[11] = 1
	mad := in[16:]
	mad[0] = 1
	mad[1] = 1
	mad[2] = 1
	mad[3] = 2
	binary.BigEndian.PutUint16(mad[16:], management.AttrPortInfo)
	info := a.ib.port.PortInfo()
	copy(mad[64:], info[:])
	mad[100] = 1 << 4
	if out := firmware(t, a, 0x50d, in, 272); out[0] != 0 || binary.BigEndian.Uint16(out[20:22]) != 0 {
		t.Fatal("port MTU update failed")
	}
	if q, err := a.ib.engine.QP(aq); err != nil || q.State != transport.Error {
		t.Fatal("oversized active path survived MTU reduction")
	}
	qpn := ibCreateQP(t, a, 0, false)
	request := make([]byte, 272)
	binary.BigEndian.PutUint32(request[8:], qpn)
	request[24+8] = 5 << 5
	request[24+61] = 1
	if out := firmware(t, a, 0x502, request, 16); out[0] == 0 {
		t.Fatal("accepted a path exceeding the port MTU")
	}
	if q, err := a.ib.engine.QP(qpn); err != nil || q.State != transport.Reset {
		t.Fatal("failed MTU validation changed QP state")
	}
}

func TestInfiniBandCapabilitiesAreSeparateFromEthernet(t *testing.T) {
	m, _ := ibFirmwareFixture(t, 0x100)
	caps := m.maximumCaps()
	for name, want := range map[string]uint64{"port_type": 0, "rc": 1, "ud": 1, "xrc": 1, "vport_counters": 0, "roce": 0, "ib_virt": 0, "eth_net_offloads": 0, "nic_flow_table": 0} {
		if got := get(caps[:], "cmd_hca_cap", name); got != want {
			t.Fatalf("%s=%d want %d", name, got, want)
		}
	}
	e, _ := newTestModel(t)
	caps = e.maximumCaps()
	if get(caps[:], "cmd_hca_cap", "port_type") != 1 || get(caps[:], "cmd_hca_cap", "rc") != 0 {
		t.Fatal("changed Ethernet profile")
	}
}
