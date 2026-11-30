// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package roce

import (
	"bytes"
	"encoding/hex"
	"testing"
)

func TestPublicNPCCMADResponse(t *testing.T) {
	// Input MAD and output header from actual public DOCA 3.3.0109
	// pcc_np_dev_event_handle, stopped at the application callback. Its packet
	// input is synthetic; this checks construction, not full wire admission.
	input, _ := hex.DecodeString("0121010100000000000102030405060708090a0b0c0d0e0f101112131415161718191a1b")
	expected, _ := hex.DecodeString("010d018100000000000102030405060708090a0b0c0d0e0f101112131415161700000000")
	payload := [12]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}
	response, err := CCMADResponse(input, payload)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(response[:36], expected) || !bytes.Equal(response[36:], payload[:]) {
		t.Fatalf("public response mismatch: %x", response)
	}
	input[8] ^= 0xff
	if response[8] != expected[8] {
		t.Fatal("response aliases request")
	}
	for n := 0; n < 36; n++ {
		if _, err := CCMADResponse(input[:n], payload); err == nil {
			t.Fatalf("accepted truncated header %d", n)
		}
	}
}

func TestMatchPublicNPCCMADResponse(t *testing.T) {
	request, _ := hex.DecodeString("0121010100000000000102030405060708090a0b0c0d0e0f101112131415161718191a1b")
	// Independent captured header, not a round trip through our builder.
	response, _ := hex.DecodeString("010d018100000000000102030405060708090a0b0c0d0e0f1011121314151617000000000102030405060708090a0b0c")
	want := [12]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}
	got, err := MatchCCMADResponse(request, response)
	if err != nil || got != want {
		t.Fatal(got, err)
	}
	for n := 0; n < len(response); n++ {
		if _, err := MatchCCMADResponse(request, response[:n]); err == nil {
			t.Fatal("truncated response accepted", n)
		}
	}
	for n := 0; n < 36; n++ {
		if _, err := MatchCCMADResponse(request[:n], response); err == nil {
			t.Fatal("truncated request accepted", n)
		}
	}
	if _, err := MatchCCMADResponse(request, append(append([]byte(nil), response...), 0)); err == nil {
		t.Fatal("extended response accepted by fixed path")
	}
	// Every header byte is constrained, including the entire echoed context.
	for i := 0; i < 36; i++ {
		bad := append([]byte(nil), response...)
		bad[i] ^= 1
		if result, err := MatchCCMADResponse(request, bad); err == nil || result != ([12]byte{}) {
			t.Fatal("malformed header admitted", i, result, err)
		}
	}
	// Application payload is opaque, and the caller owns the returned copy.
	for i := 36; i < 48; i++ {
		response[i] ^= 0xff
	}
	if got != want {
		t.Fatal("returned payload aliases input")
	}
	if _, err := MatchCCMADResponse(request, response); err != nil {
		t.Fatal("opaque payload interpreted", err)
	}
}

func TestCCMADPacketPeerMatching(t *testing.T) {
	requestBytes, _ := hex.DecodeString("0121010100000000000102030405060708090a0b0c0d0e0f101112131415161718191a1b")
	responseBytes, _ := hex.DecodeString("010d018100000000000102030405060708090a0b0c0d0e0f1011121314151617000000000102030405060708090a0b0c")
	request := Packet{Opcode: UDSendOnly, QPN: 1, SourceQPN: 2, QKey: 0x80010000, SourcePort: 12345,
		SourceMAC: [6]byte{2, 0, 0, 0, 0, 1}, DestinationMAC: [6]byte{2, 0, 0, 0, 0, 2},
		SourceIP: [4]byte{192, 0, 2, 1}, DestinationIP: [4]byte{192, 0, 2, 2}, Payload: requestBytes}
	response := Packet{Opcode: UDSendOnly, QPN: 1, SourceQPN: 1, QKey: 0x80010000, SourcePort: 12345,
		SourceMAC: request.DestinationMAC, DestinationMAC: request.SourceMAC,
		SourceIP: request.DestinationIP, DestinationIP: request.SourceIP, Payload: responseBytes,
		DSCP: 48, Solicited: true, AckRequest: true}
	wire, err := Encode(response)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := Decode(wire)
	if err != nil {
		t.Fatal(err)
	}
	if payload, err := MatchCCMADPacket(request, decoded); err != nil || !bytes.Equal(payload[:], responseBytes[36:]) {
		t.Fatal(payload, err)
	}
	mutations := []func(*Packet){
		func(p *Packet) { p.Opcode = CNP },
		func(p *Packet) { p.QPN++ }, func(p *Packet) { p.SourceQPN++ }, func(p *Packet) { p.QKey++ },
		func(p *Packet) { p.SourceMAC[5]++ }, func(p *Packet) { p.DestinationMAC[5]++ },
		func(p *Packet) { p.SourceIP[3]++ }, func(p *Packet) { p.DestinationIP[3]++ },
		func(p *Packet) { p.SourcePort++ },
	}
	for i, change := range mutations {
		bad := decoded
		change(&bad)
		if _, err := MatchCCMADPacket(request, bad); err == nil {
			t.Fatal("foreign transport accepted", i)
		}
	}
}
