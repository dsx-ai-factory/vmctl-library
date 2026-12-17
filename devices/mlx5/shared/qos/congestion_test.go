// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package qos

import "testing"

func TestCNPDSCPBoundsIsolationAndValidation(t *testing.T) {
	p, other := NewPort(), NewPort()
	in := make([]byte, 288)
	put(in, 0, 16, 0x825)
	in[11] = 2
	in[15] = 8
	for _, v := range []byte{0, 48, 63} {
		in[58] = v
		if p.Congestion(0x825, in, make([]byte, 16)) != 0 || p.CNPDSCP != v {
			t.Fatal("DSCP bound")
		}
	}
	before := p
	for _, kind := range []string{"uid", "protocol", "selector", "reserved", "overflow", "length"} {
		b := append([]byte(nil), in...)
		switch kind {
		case "uid":
			b[3] = 1
		case "protocol":
			b[11] = 1
		case "selector":
			b[15] = 9
		case "reserved":
			b[32] = 1
		case "overflow":
			b[58] = 64
		case "length":
			b = b[:287]
		}
		if p.Congestion(0x825, b, make([]byte, 16)) != 3 || p != before {
			t.Fatalf("bad %s changed state", kind)
		}
	}
	query := make([]byte, 16)
	put(query, 0, 16, 0x824)
	query[11] = 2
	out := make([]byte, 272)
	if p.Congestion(0x824, query, out) != 0 || out[42] != 63 || other.CNPDSCP != 0 {
		t.Fatal("readback/isolation")
	}
}
