// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/nvidia-dev/vmctl/devices/mlx5/ib/transport"
)

func TestInfiniBandGlobalUDStockWQEAndReceiveCQE(t *testing.T) {
	m, mem, a, b := ibLocalFixture(t, 2)
	gid, err := m.ib.port.GID(0)
	if err != nil {
		t.Fatal(err)
	}
	payload := []byte("global UD")
	w := make([]byte, 80)
	w[3], w[11] = 0x0a, 8
	av := w[16:64]
	binary.BigEndian.PutUint32(av[:4], 0x11111111)
	binary.BigEndian.PutUint32(av[8:12], b)
	av[12], av[26], av[27] = 5, 0xab, 17
	binary.BigEndian.PutUint32(av[28:32], 1<<30|0x12345)
	copy(av[32:48], gid[:])
	binary.BigEndian.PutUint32(w[64:68], 0x80000000|uint32(len(payload)))
	copy(w[68:], payload)
	r, err := decodeInfiniBandSend(m.ib.qps[a], w, 0x0a00000011)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.bindInfiniBandSend(m.ib.qps[a], &r); err != nil {
		t.Fatal(err)
	}
	if !r.Local || r.DestinationLID != 1 || r.Route.SourceGID != gid || r.Route.DestinationGID != gid {
		t.Fatalf("global GID did not resolve to local endpoint: %+v", r)
	}
	rq := m.ib.qps[b]
	rw := make([]byte, 1<<rq.rq.logStride)
	binary.BigEndian.PutUint32(rw[:4], uint32(40+len(payload)))
	binary.BigEndian.PutUint32(rw[4:8], 0x144)
	binary.BigEndian.PutUint64(rw[8:16], 0x70000)
	if err := m.ringTransfer(rq.rq, 0, rw, true); err != nil {
		t.Fatal(err)
	}
	if done, err := m.postInfiniBandReceive(rq); !done || err != nil {
		t.Fatalf("receive admission %v %v", done, err)
	}
	if err := m.ib.engine.PostSend(a, r); err != nil {
		t.Fatal(err)
	}
	if err := m.drainInfiniBandLoopback(); err != nil {
		t.Fatal(err)
	}
	if err := m.drainInfiniBandCompletions(); err != nil {
		t.Fatal(err)
	}
	grh := mem.data[0x70000:0x70028]
	if binary.BigEndian.Uint32(grh[:4]) != 0x6ab12345 || grh[6] != 0x1b || !bytes.Equal(grh[8:24], gid[:]) || !bytes.Equal(grh[24:], gid[:]) || !bytes.Equal(mem.data[0x70028:0x70028+len(payload)], payload) {
		t.Fatalf("invalid native receive prefix %x", grh)
	}
	cqe := mem.data[0x41000:0x41040]
	if binary.BigEndian.Uint32(cqe[44:48]) != uint32(40+len(payload)) || binary.BigEndian.Uint32(cqe[24:28]) != 1<<28|5<<24|a || cqe[63]>>4 != 2 {
		t.Fatalf("invalid global UD completion %x", cqe)
	}
}

func TestInfiniBandGlobalDestinationCannotFallBackToLocalLID(t *testing.T) {
	m, _, a, b := ibLocalFixture(t, 2)
	gid, err := m.ib.port.GID(0)
	if err != nil {
		t.Fatal(err)
	}
	for name, edit := range map[string]func(*transport.SendRequest){
		"foreign GID local LID": func(r *transport.SendRequest) { r.Route.DestinationGID[15] ^= 0x80; r.DestinationLID = 1 },
		"local GID foreign LID": func(r *transport.SendRequest) { r.DestinationLID = 2 },
		"absent GID":            func(r *transport.SendRequest) { r.Route.DestinationGID = [16]byte{} },
		"unassigned SGID":       func(r *transport.SendRequest) { r.SourceGIDIndex = 1 },
		"out of range SGID":     func(r *transport.SendRequest) { r.SourceGIDIndex = 8 },
	} {
		t.Run(name, func(t *testing.T) {
			r := transport.SendRequest{Operation: transport.Send, DestinationQPN: b, Route: transport.GlobalRoute{Present: true, DestinationGID: gid}}
			edit(&r)
			if err := m.bindInfiniBandSend(m.ib.qps[a], &r); err == nil {
				t.Fatalf("accepted invalid GID route %+v", r)
			}
		})
	}
}

func TestInfiniBandGlobalQPPathAndSessionOpcode(t *testing.T) {
	m, _, a, b := ibLocalFixture(t, 0)
	gid, err := m.ib.port.GID(0)
	if err != nil {
		t.Fatal(err)
	}
	c := make([]byte, 232)
	c[29] = 0x80 // grh bit at primary ADS +0x28.
	c[35] = 17
	binary.BigEndian.PutUint32(c[36:40], 0x0ab12345)
	copy(c[40:56], gid[:])
	c[60] = 5
	next := m.ib.qps[a].config
	if err := m.configureInfiniBandPath(c, &next); err != nil {
		t.Fatal(err)
	}
	if !next.Route.Present || next.Route.SourceGID != gid || next.DestinationLID != 1 || next.Route.FlowLabel != 0x12345 || next.Route.TrafficClass != 0xab || next.Route.ServiceLevel != 5 || next.Route.HopLimit != 17 {
		t.Fatalf("incorrect QPC path %+v", next)
	}
	// A blocked remote packet remains current when its BTH follows a GRH.
	p := transport.Packet{Opcode: transport.OpSendOnly, SourceQPN: a, DestinationQPN: b, SourceGeneration: m.ib.sessions.local[a], DestinationGeneration: 99, PKey: 0xffff, Route: next.Route}
	m.ib.sessions.peer[b] = 99
	wire, err := marshalInfiniBandSession(p)
	if err != nil {
		t.Fatal(err)
	}
	if !m.currentInfiniBandSession(wire) {
		t.Fatal("global BTH opcode was read at the old non-GRH offset")
	}
	p.Route.SourceGID[15] ^= 0x80
	stale, err := marshalInfiniBandSession(p)
	if err != nil {
		t.Fatal(err)
	}
	if m.currentInfiniBandSession(stale) {
		t.Fatal("serialized packet with an unassigned source GID survived the egress recheck")
	}
}

func TestInfiniBandAtomicStockWQEDecode(t *testing.T) {
	for opcode, operation := range map[byte]transport.Operation{0x11: transport.CompareSwap, 0x12: transport.FetchAdd} {
		q := &infiniBandQP{config: transport.QPConfig{Type: transport.RC}}
		w := make([]byte, 64)
		w[3] = opcode
		binary.BigEndian.PutUint64(w[16:24], 0x100000)
		binary.BigEndian.PutUint32(w[24:28], 0x1234)
		binary.BigEndian.PutUint64(w[32:40], 0x8877665544332211)
		binary.BigEndian.PutUint64(w[40:48], 0x1122334455667788)
		binary.BigEndian.PutUint32(w[48:52], 8)
		binary.BigEndian.PutUint32(w[52:56], 0x144)
		binary.BigEndian.PutUint64(w[56:64], 0x200000)
		r, err := decodeInfiniBandSend(q, w, 7)
		if err != nil || r.Operation != operation || r.RemoteAddress != 0x100000 || r.RemoteKey != 0x1234 || r.SwapAdd != 0x8877665544332211 || r.Compare != 0x1122334455667788 || len(r.SGEs) != 1 || r.SGEs[0].Address != 0x200000 {
			t.Fatalf("atomic WQE decode %+v error %v", r, err)
		}
		w[48] = 0x80
		if _, err := decodeInfiniBandSend(q, w, 7); err == nil {
			t.Fatal("accepted inline atomic")
		}
		q.config.Type = transport.UD
		if _, err := decodeInfiniBandSend(q, w, 7); err == nil {
			t.Fatal("accepted UD atomic")
		}
	}
}

func TestInfiniBandGlobalFaultTargetsBTHAndAtomicOpcodes(t *testing.T) {
	for _, opcode := range []uint8{transport.OpSendOnly, transport.OpCompareSwap, transport.OpFetchAdd, transport.OpAtomicACK} {
		route := transport.GlobalRoute{Present: true, SourceGID: [16]byte{0xfe, 0x80, 1}, DestinationGID: [16]byte{0xfe, 0x80, 2}, TrafficClass: 0xab, FlowLabel: 0x12345}
		p := transport.Packet{Opcode: opcode, SourceQPN: 3, DestinationQPN: 4, SourceGeneration: 5, DestinationGeneration: 6, PSN: 0x123456, Route: route}
		wire, err := marshalInfiniBandSession(p)
		if err != nil {
			t.Fatal(err)
		}
		target := "rc-request"
		if opcode == transport.OpAtomicACK {
			target = "rc-response"
		}
		f, err := newInfiniBandFaults(InfiniBandFaultConfig{Mode: "malformed", Target: target, Count: 1}, "b")
		if err != nil {
			t.Fatal(err)
		}
		candidate, ok := f.candidate(wire)
		if !ok || candidate.opcode != opcode || candidate.psn != p.PSN {
			t.Fatalf("wrong global fault selection %+v eligible %v", candidate, ok)
		}
		bad, dropped := f.apply(wire)
		if dropped || f.stats.Applied != 1 || !bytes.Equal(bad[ibSessionHeader+8:ibSessionHeader+48], wire[ibSessionHeader+8:ibSessionHeader+48]) {
			t.Fatal("malformed injection modified GRH instead of BTH")
		}
		if _, err := transport.Parse(bad[ibSessionHeader:]); err == nil {
			t.Fatal("malformed global BTH was accepted")
		}
	}
}
