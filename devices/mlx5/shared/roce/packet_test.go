// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package roce

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"testing"
)

func TestWriteRoundTripAndCorruption(t *testing.T) {
	for _, n := range []int{0, 1, 3, 4, 256, 4096} {
		p := Packet{Opcode: WriteOnly, QPN: 0x123456, PSN: 0xabcdef, Address: 0x123456789abcdef0, Key: 0x87654321, Length: uint32(n), Payload: bytes.Repeat([]byte{0x5a}, n), AckRequest: true}
		b, err := Encode(p)
		if err != nil {
			t.Fatal(err)
		}
		got, err := Decode(b)
		if err != nil {
			t.Fatal(err)
		}
		if got.QPN != p.QPN || got.PSN != p.PSN || got.Key != p.Key || got.Address != p.Address || !got.AckRequest || !bytes.Equal(got.Payload, p.Payload) {
			t.Fatalf("round trip: %+v", got)
		}
		b[50] ^= 1
		if _, err := Decode(b); err == nil {
			t.Fatal("accepted corrupt BTH")
		}
	}
}
func TestInvariantTTL(t *testing.T) {
	b, err := Encode(Packet{Opcode: Ack, QPN: 1, PSN: 2})
	if err != nil {
		t.Fatal(err)
	}
	b[22]--
	b[24] = 0
	b[25] = 0
	c := checksum(b[14:34])
	b[24] = byte(c >> 8)
	b[25] = byte(c)
	if _, err := Decode(b); err != nil {
		t.Fatal(err)
	}
}

func TestCNPFraming(t *testing.T) {
	b, err := Encode(Packet{Opcode: CNP, QPN: 0x123456})
	if err != nil {
		t.Fatal(err)
	}
	if len(b) != 74 || b[42] != 0x81 || b[46] != 0x40 || !bytes.Equal(b[54:70], make([]byte, 16)) {
		t.Fatalf("CNP wire %x", b)
	}
	p, err := Decode(b)
	if err != nil || p.QPN != 0x123456 || len(p.Payload) != 0 {
		t.Fatalf("decode %+v %v", p, err)
	}
	for _, mutate := range []func([]byte){func(b []byte) { b[43] = 0x10 }, func(b []byte) { b[50] = 0x80 }, func(b []byte) { b[53] = 1 }} {
		bad := append([]byte(nil), b...)
		mutate(bad)
		binary.LittleEndian.PutUint32(bad[len(bad)-4:], icrc(bad[14:len(bad)-4]))
		if _, err := Decode(bad); err == nil {
			t.Fatal("accepted malformed CNP")
		}
	}
	for _, p := range []Packet{{Opcode: CNP, PSN: 1}, {Opcode: CNP, AckRequest: true}, {Opcode: CNP, Payload: []byte{1}}} {
		if _, err := Encode(p); err == nil {
			t.Fatal("encoded malformed CNP")
		}
	}
}

// Probe priority uses the IPv4 DSCP bits, independent of ECN. Changing these
// mutable bits updates the IPv4 checksum but must preserve the RoCE ICRC.
func TestTrafficClass(t *testing.T) {
	base, err := Encode(Packet{Opcode: CNP, QPN: 7})
	if err != nil {
		t.Fatal(err)
	}
	for dscp := byte(0); dscp < 64; dscp++ {
		for ecn := byte(0); ecn < 4; ecn++ {
			frame, err := Encode(Packet{Opcode: CNP, QPN: 7, DSCP: dscp, ECN: ecn})
			if err != nil {
				t.Fatal(err)
			}
			if frame[15] != dscp<<2|ecn || !bytes.Equal(frame[len(frame)-4:], base[len(base)-4:]) {
				t.Fatalf("traffic class/ICRC mismatch: %d/%d", dscp, ecn)
			}
			decoded, err := Decode(frame)
			if err != nil || decoded.DSCP != dscp || decoded.ECN != ecn {
				t.Fatalf("traffic class lost: %+v %v", decoded, err)
			}
		}
	}
	for _, p := range []Packet{{Opcode: CNP, DSCP: 64}, {Opcode: CNP, ECN: 4}} {
		if _, err := Encode(p); err == nil {
			t.Fatal("accepted overflowing traffic class")
		}
	}
}

func TestPublicNPUDTransport(t *testing.T) {
	// Captured from public DOCA 3.3.0109 CX9 pcc_np_dev_event_handle,
	// before its user callback; BTH+DETH bytes only (no offload placeholders).
	expected, _ := hex.DecodeString("6440ffff00000001800000008001000000000001")
	for _, size := range []int{0, 1, 3, 48, 4096} {
		p := Packet{Opcode: UDSendOnly, QPN: 1, SourceQPN: 1, QKey: 0x80010000, Solicited: true, AckRequest: true, DSCP: 10, SourcePort: 12345, Payload: bytes.Repeat([]byte{0x42}, size)}
		frame, err := Encode(p)
		if err != nil {
			t.Fatal(err)
		}
		want := append([]byte(nil), expected...)
		want[1] |= byte((-size)&3) << 4
		if !bytes.Equal(frame[42:62], want) {
			t.Fatalf("public NP transport mismatch: %x", frame[42:62])
		}
		got, err := Decode(frame)
		if err != nil || got.SourceQPN != 1 || got.QKey != p.QKey || got.SourcePort != 12345 || !got.Solicited || !got.AckRequest || !bytes.Equal(got.Payload, p.Payload) {
			t.Fatalf("UD decode: %+v %v", got, err)
		}
		frame[54] ^= 1
		if _, err := Decode(frame); err == nil {
			t.Fatal("UD key corruption passed ICRC")
		}
	}
	if _, err := Encode(Packet{Opcode: UDSendOnly, SourceQPN: 1 << 24}); err == nil {
		t.Fatal("source QPN overflow")
	}
}
