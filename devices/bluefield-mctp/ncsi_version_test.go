// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package main

import (
	"bytes"
	"testing"
)

func versionRequest(command, component, pending, length byte, wire []byte) []byte {
	payloadLen := 12 + len(wire)
	request := make([]byte, 16+((payloadLen+3)&^3)+4)
	request[1], request[4], request[5], request[7] = 1, 0x50, 0x7f, byte(payloadLen)
	copy(request[16:], []byte{0, 0, 0x81, 0x19, 0, command, 0x35, component, pending, 0, 0, length})
	copy(request[28:], wire)
	return request
}

func TestNCSIVersionMetadataRoundTripsObservedWrites(t *testing.T) {
	var versions ncsiVersions
	cases := []struct {
		component, pending, length byte
		wire                       []byte
	}{
		{2, 0, 10, []byte{0x32, 0x2d, 0x46, 0x42, 0x34, 0x30, 0x2e, 0x36, 0, 0, 0x38, 0x2d}},
		{2, 0x80, 0, nil},
		{3, 0, 0, nil},
		{3, 0x80, 4, []byte{'3', '2', '1', '0'}},
	}
	for _, item := range cases {
		request := versionRequest(0x12, item.component, item.pending, item.length, item.wire)
		response := handleNCSI(request, 0, "", &versions)
		expect := []byte{0, 0, 0, 0, 0, 0, 0x81, 0x19, 0, 0x12, 0x35, 0}
		if len(response) != 32 || !bytes.Equal(response[16:28], expect) {
			t.Fatalf("set %d/%#x: want %x, got %x", item.component, item.pending, expect, response)
		}
	}
	for _, item := range cases {
		request := versionRequest(0x13, item.component, item.pending, 0, nil)
		response := handleNCSI(request, 0, "", &versions)
		if len(response) < 36 || response[31] != item.length || !bytes.Equal(response[32:len(response)-4], item.wire) {
			t.Fatalf("get %d/%#x: want length %d and data %x, got %x", item.component, item.pending, item.length, item.wire, response)
		}
	}
}

func TestNCSIVersionMetadataRejectsMalformedWrite(t *testing.T) {
	var versions ncsiVersions
	malformed := versionRequest(0x12, 2, 0, 8, []byte{1, 2, 3, 4})
	response := handleNCSI(malformed, 0, "", &versions)
	if len(response) < 20 || !bytes.Equal(response[16:20], []byte{0, 3, 0x7f, 0xff}) {
		t.Fatalf("malformed write received %x", response)
	}
	if versions[0][0].set {
		t.Fatal("malformed write set the version")
	}
}
