// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package main

import (
	"strings"
	"testing"
)

func requestFrame(netfn, command byte, payload ...byte) []byte {
	header := checksum([]byte{ipmbAddress << 1, netfn << 2})
	body := append([]byte{0x40, 0x04, command}, payload...)
	return append(header[1:], checksum(body)...)
}

func transactIPMB(t *testing.T, p *inventoryIPMB, frame []byte) (byte, []byte) {
	t.Helper()
	if !p.Start(false) {
		t.Fatal("request START was rejected")
	}
	for _, b := range frame {
		if !p.Write(b) {
			t.Fatal("request byte was rejected")
		}
	}
	p.Stop()
	return p.I2CReply()
}

func TestIPMBReplyFitsNativeABI(t *testing.T) {
	p, err := newInventoryIPMB("02:00:00:02:00:02", "VMCTL-FRU-01")
	if err != nil {
		t.Fatal(err)
	}
	if err := p.addFirmwareInfo(func(key string) (string, bool) {
		return strings.Repeat("A", 255), key == "os_version"
	}); err != nil {
		t.Fatal(err)
	}
	dest, reply := transactIPMB(t, p, requestFrame(0x0a, 0x11, 1, 0, 0, 255))
	if len(reply) != 255 {
		t.Fatalf("firmware FRU reply = %d bytes; want 255", len(reply))
	}
	if dest != 0x20 || reply[5] != 0 || reply[6] != 247 {
		t.Fatalf("invalid FRU read response: destination=%#x reply=%x", dest, reply)
	}
	if !validSum(reply[:2], dest<<1) || !validSum(reply[2:], 0) {
		t.Fatal("reply checksum is invalid")
	}
	if _, next := p.I2CReply(); len(next) != 0 {
		t.Fatal("reply was not consumed")
	}
}
