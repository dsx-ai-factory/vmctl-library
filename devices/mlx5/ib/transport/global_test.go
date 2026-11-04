// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package transport

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"reflect"
	"testing"
)

func globalTestRoute() GlobalRoute {
	return GlobalRoute{Present: true, SourceGID: [16]byte{0xfe, 0x80, 0, 0, 0, 0, 0, 0, 1},
		DestinationGID: [16]byte{0xfe, 0x80, 0, 0, 0, 0, 0, 0, 2}, FlowLabel: 0x12345, TrafficClass: 0xab, HopLimit: 17, ServiceLevel: 5}
}

func TestGlobalWireHeadersAndAtomicLayouts(t *testing.T) {
	for _, opcode := range []uint8{OpUDSendOnly, OpSendOnly, OpWriteOnly, OpReadRequest, OpACK, OpCompareSwap, OpFetchAdd, OpAtomicACK, OpUCSendOnly, OpUCWriteOnly} {
		t.Run(fmt.Sprintf("opcode_%02x", opcode), func(t *testing.T) {
			p := Packet{Opcode: opcode, SourceLID: 1, DestinationQPN: 4, PKey: 0xffff, PSN: 0x123456, Route: globalTestRoute()}
			switch opcode {
			case OpUDSendOnly:
				p.SourceQPN, p.QKey = 3, 0x1234
				p.Payload = []byte("global payload")
			case OpSendOnly, OpUCSendOnly:
				p.Payload = []byte("global payload")
			case OpWriteOnly, OpUCWriteOnly, OpReadRequest:
				p.RemoteAddress, p.RemoteKey, p.Length = 0x100002000, 0x1234, 14
				if opcode != OpReadRequest {
					p.Payload = []byte("global payload")
				}
			case OpACK:
				p.Syndrome, p.MSN = AckOK, 1
			case OpAtomicACK:
				p.Syndrome, p.MSN, p.AtomicResult = AckOK, 1, 0x1122334455667788
			case OpCompareSwap, OpFetchAdd:
				p.RemoteAddress, p.RemoteKey, p.Compare, p.SwapAdd = 0x100002000, 0x1234, 0x1122334455667788, 0x8877665544332211
			}
			wire, err := Marshal(p)
			if err != nil {
				t.Fatal(err)
			}
			if wire[1] != 0x53 || binary.BigEndian.Uint32(wire[8:12]) != 0x6ab12345 || wire[14] != 0x1b || wire[15] != 17 || int(binary.BigEndian.Uint16(wire[12:14])) != len(wire)-44 {
				t.Fatalf("incorrect LRH/GRH encoding %x", wire[:48])
			}
			got, err := Parse(wire)
			if len(got.Payload) == 0 {
				got.Payload = nil
			}
			if err != nil || !reflect.DeepEqual(got, p) {
				t.Fatalf("round trip got %+v error %v; want %+v", got, err, p)
			}
			if opcode == OpCompareSwap || opcode == OpFetchAdd {
				if len(wire) != 88 || binary.BigEndian.Uint64(wire[72:80]) != p.SwapAdd || binary.BigEndian.Uint64(wire[80:88]) != p.Compare {
					t.Fatal("invalid AtomicETH layout")
				}
			}
			if opcode == OpAtomicACK && (len(wire) != 72 || binary.BigEndian.Uint64(wire[64:72]) != p.AtomicResult) {
				t.Fatal("invalid AtomicAckETH layout")
			}
		})
	}
}

func TestGlobalWireRejectsMalformedGRH(t *testing.T) {
	wire, err := Marshal(Packet{Opcode: OpUDSendOnly, Route: globalTestRoute(), Payload: []byte{1}})
	if err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func([]byte){
		"version":             func(b []byte) { b[8] = 0x40 },
		"next header":         func(b []byte) { b[14] = 17 },
		"payload length":      func(b []byte) { b[13]++ },
		"missing destination": func(b []byte) { clear(b[32:48]) },
		"multicast":           func(b []byte) { b[32] = 0xff },
		"padding":             func(b []byte) { b[len(b)-1] = 1 },
	} {
		t.Run(name, func(t *testing.T) {
			b := bytes.Clone(wire)
			mutate(b)
			if _, err := Parse(b); err == nil {
				t.Fatal("accepted malformed GRH packet")
			}
		})
	}
	for n := 0; n < 60; n++ {
		if _, err := Parse(wire[:n]); err == nil {
			t.Fatalf("accepted %d-byte truncated packet", n)
		}
	}
	zeroHop := globalTestRoute()
	zeroHop.HopLimit = 0
	if _, err := Marshal(Packet{Opcode: OpSendOnly, Route: zeroHop}); err != nil {
		t.Fatalf("local endpoint delivery needs no forwarding hop: %v", err)
	}
}

func TestUDGlobalReceiveWritesGRHAcrossSGEs(t *testing.T) {
	a, b, _, mb := pair(t, UD)
	route := globalTestRoute()
	a.SetGIDs([][16]byte{route.SourceGID})
	b.SetGIDs([][16]byte{route.DestinationGID})
	payload := []byte("UD receive payload")
	r := ReceiveRequest{WorkID: 99, ReserveGRH: true, SGEs: []SGE{{Address: 0, Length: 17, Key: 12}, {Address: 100, Length: 23, Key: 12}, {Address: 200, Length: uint32(len(payload)), Key: 12}}}
	if err := b.PostReceive(4, r); err != nil {
		t.Fatal(err)
	}
	if err := a.PostSend(3, SendRequest{Operation: Send, Inline: payload, DestinationQPN: 4, QKey: 0x1234, Route: route, Signaled: true}); err != nil {
		t.Fatal(err)
	}
	pump(t, a, b)
	completion(t, a, false, Success)
	c := completion(t, b, true, Success)
	if !c.GRH || c.ServiceLevel != 5 || c.Length != uint32(len(payload)) {
		t.Fatalf("incorrect GRH completion %+v", c)
	}
	grh := append(bytes.Clone(mb.data[:17]), mb.data[100:123]...)
	if binary.BigEndian.Uint32(grh[:4]) != 0x6ab12345 || grh[6] != 0x1b || !bytes.Equal(grh[8:24], route.SourceGID[:]) || !bytes.Equal(grh[24:40], route.DestinationGID[:]) || !bytes.Equal(mb.data[200:200+len(payload)], payload) {
		t.Fatalf("invalid GRH %x or payload", grh)
	}
}

func TestGlobalReceiveRejectsForeignGIDBeforeDMA(t *testing.T) {
	_, b, _, mb := pair(t, UD)
	route := globalTestRoute()
	b.SetGIDs([][16]byte{route.DestinationGID})
	if err := b.PostReceive(4, ReceiveRequest{ReserveGRH: true, SGEs: []SGE{{Length: 100, Key: 12}}}); err != nil {
		t.Fatal(err)
	}
	route.DestinationGID[15] = 99
	p := Packet{Opcode: OpUDSendOnly, SourceLID: 1, DestinationLID: 2, DestinationQPN: 4, QKey: 0x1234, PKey: 0xffff, Route: route, Payload: []byte("reject")}
	if err := b.Receive(p); err == nil {
		t.Fatal("foreign GID fell back to matching LID")
	}
	if mb.writes != 0 || len(b.qps[4].receives) != 1 || len(b.completions) != 0 {
		t.Fatal("rejected destination consumed or modified receive")
	}
	p.Route.DestinationGID[15] = 0
	mb.access[LocalWrite] = false
	if err := b.Receive(p); err != nil {
		t.Fatal(err)
	}
	completion(t, b, true, LocalProtectionError)
	if mb.writes != 0 {
		t.Fatal("GRH was written before payload protection was validated")
	}
}

func TestGlobalConnectedSendReadWriteWithZeroDLID(t *testing.T) {
	for _, op := range []Operation{Send, Read, Write} {
		t.Run([]string{"send", "write", "read"}[op], func(t *testing.T) {
			a, b, ma, mb := pair(t, RC)
			route := globalTestRoute()
			a.SetGIDs([][16]byte{route.SourceGID})
			b.SetGIDs([][16]byte{route.DestinationGID})
			for i, e := range []*Engine{a, b} {
				c, err := e.QP(uint32(i + 3))
				if err != nil {
					t.Fatal(err)
				}
				c.Route, c.DestinationLID = route, 0
				if i == 1 {
					c.Route.SourceGID, c.Route.DestinationGID = route.DestinationGID, route.SourceGID
				}
				if err := e.ModifyQP(c); err != nil {
					t.Fatal(err)
				}
			}
			payload := bytes.Repeat([]byte("global RC "), 100)
			r := SendRequest{Operation: op, Signaled: true, RemoteAddress: 2048, RemoteKey: 12}
			if op == Read {
				copy(mb.data[2048:], payload)
				r.SGEs = []SGE{{Length: uint32(len(payload)), Key: 11}}
			} else {
				r.Inline = payload
			}
			if op == Send {
				if err := b.PostReceive(4, ReceiveRequest{SGEs: []SGE{{Address: 2048, Length: uint32(len(payload)), Key: 12}}}); err != nil {
					t.Fatal(err)
				}
			}
			if err := a.PostSend(3, r); err != nil {
				t.Fatal(err)
			}
			pump(t, a, b)
			completion(t, a, false, Success)
			got := mb.data[2048 : 2048+len(payload)]
			if op == Read {
				got = ma.data[:len(payload)]
			}
			if !bytes.Equal(got, payload) {
				t.Fatal("global connected data mismatch")
			}
		})
	}
}
