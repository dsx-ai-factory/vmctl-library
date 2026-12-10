// SPDX-License-Identifier: MIT
// Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.

package main

import (
	"bytes"
	"testing"
)

func TestTriggeredDeviceIDProbe(t *testing.T) {
	p := deviceIDProbe{inventoryIPMB: &inventoryIPMB{}}
	p.Start(false)
	for _, v := range []byte{0x18, 0x88, 0x40, 0, 1, 0xbf} {
		p.Write(v)
	}
	p.Stop()
	dst, request := p.I2CReply()
	if dst != 0x20 || !bytes.Equal(request, []byte{0x18, 0xa8, 0x60, 4, 1, 0x9b}) {
		t.Fatalf("request dst=%x bytes=%x", dst, request)
	}
	response := append([]byte{0x1c, 0x84}, checksum([]byte{0x40, 4, 1, 0, 1, 0, 1, 0, 0x51, 0, 0x19, 0x81, 0, 1, 0})...)
	deliver := func(data []byte) {
		p.Start(false)
		for _, v := range data {
			p.Write(v)
		}
		p.Stop()
	}
	response[3] ^= 4
	deliver(response)
	if p.complete {
		t.Fatal("accepted invalid response")
	}
	response[3] ^= 4
	deliver(response)
	if !p.complete {
		t.Fatal("did not accept correlated response")
	}
	dst, reply := p.I2CReply()
	if dst != 0x20 || len(reply) < 7 || reply[0] != 7<<2 || reply[4] != 1 || reply[5] != 0 {
		t.Fatalf("missing deferred inventory response: %x", reply)
	}
}
