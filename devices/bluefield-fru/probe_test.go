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

func TestDeviceIDProbeResetAndErrorResponse(t *testing.T) {
	p := deviceIDProbe{inventoryIPMB: &inventoryIPMB{}}
	deliver := func(data []byte) (byte, []byte) {
		p.Start(false)
		for _, v := range data {
			p.Write(v)
		}
		p.Stop()
		return p.I2CReply()
	}
	inventory := []byte{0x18, 0x88, 0x40, 0, 1, 0xbf}
	errorResponse := func(sequence byte) []byte {
		return append([]byte{0x1c, 0x84}, checksum([]byte{0x40, sequence << 2, 1, 0xc1})...)
	}

	deliver(inventory)
	first := p.sequence
	p.Reset()
	if _, reply := deliver(errorResponse(first)); p.pending || p.deferred != nil || len(reply) != 0 {
		t.Fatalf("reset retained the pending transaction: reply %x", reply)
	}
	deliver(inventory)
	if p.sequence == first || !p.pending {
		t.Fatal("new probe needs a distinct sequence")
	}
	if _, reply := deliver(errorResponse(first)); !p.pending || p.complete || len(reply) != 0 {
		t.Fatalf("late response matched the new probe: reply %x", reply)
	}
	if dst, reply := deliver(errorResponse(p.sequence)); !p.complete || p.pending || dst != 0x20 || len(reply) < 7 || reply[5] != 0 {
		t.Fatalf("BMC error did not release the inventory reply: dst %x reply %x", dst, reply)
	}
	p.Reset() // Clears the retry deadline so it cannot mask a repeated probe.
	if dst, reply := deliver(inventory); p.pending || dst != 0x20 || len(reply) < 7 || reply[0] != 7<<2 {
		t.Fatalf("probe retried after receiving a correlated error: dst %x reply %x", dst, reply)
	}
}
