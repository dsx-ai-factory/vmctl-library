// SPDX-License-Identifier: MIT
// Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.

package main

import (
	"log"
	"time"
)

// deviceIDProbe sends Get Device ID to the BMC on IPMB, allowing its normal
// inventory reads to continue while waiting for an independent response.
type deviceIDProbe struct {
	*inventoryIPMB
	pending    bool
	sequence   byte
	complete   bool
	deferred   []byte
	retryAfter time.Time
}

func (p *deviceIDProbe) Reset() {
	p.inventoryIPMB.Reset()
	p.pending = false
	p.deferred = nil
	p.retryAfter = time.Time{}
}

// Delay the first inventory response until the BMC answers our request.
// If the BMC retries inventory first, the normal handler answers its retry.
func (p *deviceIDProbe) Stop() {
	r := p.request
	response := p.pending && p.receiving && len(r) >= 7 && r[0] == 7<<2 && r[2] == 0x40 && r[3] == p.sequence<<2 && r[4] == 1 && validSum(r[:2], ipmbAddress<<1) && validSum(r[2:], 0)
	if response {
		p.complete = true
		if r[5] == 0 && len(r) >= 18 {
			log.Printf("IPMB Get Device ID response from BMC: device=0x%02x manufacturer=%02x%02x%02x", r[6], r[14], r[13], r[12])
		} else {
			log.Printf("IPMB Get Device ID completion=0x%02x length=%d", r[5], len(r))
		}
	}
	p.inventoryIPMB.Stop()
	if response {
		p.pending = false
		p.dest, p.reply = 0x20, p.deferred
		p.deferred = nil
		return
	}
	if len(p.reply) == 0 {
		return
	}
	if p.complete || time.Now().Before(p.retryAfter) {
		p.deferred = nil
		p.pending = false
		return
	}
	p.retryAfter = time.Now().Add(30 * time.Second)
	p.pending = true
	p.deferred = p.reply
	p.sequence = (p.sequence + 1) & 63
	log.Printf("Sending IPMB Get Device ID to BMC, sequence=%d", p.sequence)
	header := checksum([]byte{0x40, 6 << 2})
	body := checksum([]byte{ipmbAddress << 1, p.sequence << 2, 1})
	p.dest, p.reply = 0x20, append(header[1:], body...)
}
