// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package qos

import "testing"

// Exercise the captured MFT preliminary GET before its selected SET.
// This validates configuration, not probe admission or congestion execution.
func TestCCProbeMismatchConfiguration(t *testing.T) {
	p := NewPort()
	in, out := make([]byte, 128), make([]byte, 128)
	in[2], in[9] = 8, 0x10
	if st := p.Access(ROCEACCL, false, in, out); st != 0 || out[2]&8 == 0 || out[9] != 0 || p.CCProbeMPMode != 0 {
		t.Fatal("preliminary GET", st, out[:12])
	}
	for _, mode := range []byte{1, 0, 1} {
		in[9] = mode << 4
		if st := p.Access(ROCEACCL, true, in, out); st != 0 || p.CCProbeMPMode != mode || out[9] != mode<<4 || out[2]&8 != 0 {
			t.Fatal("selected SET", mode, st)
		}
	}
	clear(in)
	if st := p.Access(ROCEACCL, true, in, out); st != 0 || p.CCProbeMPMode != 1 {
		t.Fatal("masked write changed mode")
	}
	if st := p.Access(ROCEACCL, false, in, out); st != 0 || out[2]&8 == 0 || out[9] != 0x10 {
		t.Fatal("readback", st)
	}
	p.CCPerPlane, p.AdaptiveRetransmission, p.TxWindow = true, true, true
	for _, write := range []bool{false, true} {
		for _, mode := range []byte{2, 3} {
			in[2], in[3], in[9] = 9, 3, mode<<4
			before := p
			if st := p.Access(ROCEACCL, write, in, out); st != 3 || p != before {
				t.Fatal("reserved mode not atomic", mode, write, st)
			}
		}
	}
}
