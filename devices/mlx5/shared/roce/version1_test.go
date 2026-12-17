// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package roce

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"testing"
)

func TestVersion1IndependentVector(t *testing.T) {
	// Fixed Ethernet/GRH/BTH/DETH vector; ICRC calculated independently with
	// Python zlib over the masked GRH/BTH and absent-LRH all-one prefix.
	const vector = "02000000000202000000000189156ab1234500201b25fe800000000000000200000000000001fe8000000000000002000000000000026430ffff0012345600abcdef1111111100654321090807060500000060812f94"
	wire, _ := hex.DecodeString(vector)
	p, err := Decode(wire)
	if err != nil {
		t.Fatal(err)
	}
	if !p.Version1 || p.QPN != 0x123456 || p.SourceQPN != 0x654321 || p.PSN != 0xabcdef || p.QKey != 0x11111111 || p.FlowLabel != 0x12345 || p.DSCP != 42 || p.ECN != 3 || p.HopLimit != 37 || !bytes.Equal(p.Payload, []byte{9, 8, 7, 6, 5}) {
		t.Fatalf("decoded: %+v", p)
	}
	got, err := Encode(p)
	if err != nil || !bytes.Equal(got, wire) {
		t.Fatalf("encode %x %v", got, err)
	}
	// Hop limit, traffic class, flow label and the BTH reserved byte are
	// excluded from ICRC. Addresses, lengths and payload are protected.
	for _, i := range []int{15, 16, 17, 21, 58} {
		b := bytes.Clone(wire)
		b[i] ^= 1
		if _, err := Decode(b); err != nil {
			t.Fatalf("invariant field %d: %v", i, err)
		}
	}
	for _, i := range []int{19, 22, 38, 61, 76} {
		b := bytes.Clone(wire)
		b[i] ^= 1
		if _, err := Decode(b); err == nil {
			t.Fatalf("accepted corrupt protected field %d", i)
		}
	}
	for n := 0; n < len(wire); n++ {
		if _, err := Decode(wire[:n]); err == nil {
			t.Fatalf("accepted truncation %d", n)
		}
	}
}

func TestVersion1TransportBounds(t *testing.T) {
	for _, op := range []byte{WriteFirst, WriteMiddle, WriteLast, WriteOnly, Ack, UDSendOnly} {
		for _, n := range []int{0, 1, 2, 3, 1024, 4096} {
			p := Packet{Version1: true, Opcode: op, QPN: 8, PSN: 9, SourceQPN: 10, Address: 0x1234, Key: 11, Length: uint32(n), Payload: bytes.Repeat([]byte{7}, n)}
			p.SourceGID[0] = 0xfe
			p.SourceGID[1] = 0x80
			p.SourceGID[15] = 1
			p.DestinationGID = p.SourceGID
			p.DestinationGID[15] = 2
			b, err := Encode(p)
			if err != nil {
				t.Fatal(err)
			}
			q, err := Decode(b)
			if err != nil || !q.Version1 || q.SourceGID != p.SourceGID || q.DestinationGID != p.DestinationGID || q.Opcode != op || q.PSN != p.PSN || !bytes.Equal(q.Payload, p.Payload) {
				t.Fatalf("op%d len%d: %+v %v", op, n, q, err)
			}
			if binary.BigEndian.Uint16(b[18:]) != uint16(len(b)-54) {
				t.Fatal("GRH payload length")
			}
		}
	}
	if _, err := Encode(Packet{Version1: true, Opcode: CNP}); err == nil {
		t.Fatal("v1 CNP advertised")
	}
	if _, err := Encode(Packet{Version1: true, Opcode: UDSendOnly, FlowLabel: 1 << 20}); err == nil {
		t.Fatal("oversize flow label")
	}
}
