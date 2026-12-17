// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package qos

import "testing"

func TestAccelerationSelectedFieldAndAtomicValidation(t *testing.T) {
	p, neighbor := NewPort(), NewPort()
	in := make([]byte, 128)
	in[2], in[6] = 1, 1
	out := access(t, &p, ROCEACCL, true, in)
	if !p.CCPerPlane || neighbor.CCPerPlane || out[6] != 1 || out[2] != 0 {
		t.Fatal("write/readback/isolation")
	}
	masked := make([]byte, 128)
	access(t, &p, ROCEACCL, true, masked)
	if !p.CCPerPlane {
		t.Fatal("unselected field changed")
	}
	before := p
	for _, at := range []int{0, 3, 7, 8, 127} {
		b := append([]byte(nil), in...)
		b[at] = 4
		if p.Access(ROCEACCL, true, b, make([]byte, 128)) != 3 || p != before {
			t.Fatal("unsupported field changed state", at)
		}
	}
	in[6] = 0
	access(t, &p, ROCEACCL, true, in)
	if p.CCPerPlane {
		t.Fatal("selected clear failed")
	}
}

func TestAdaptiveRetryMaskAndAtomicValidation(t *testing.T) {
	p := NewPort()
	b := make([]byte, 128)
	b[3], b[7] = 1, 1
	out := access(t, &p, ROCEACCL, true, b)
	if !p.AdaptiveRetransmission || out[7] != 1 || p.CCPerPlane {
		t.Fatal("adaptive enable")
	}
	before := p
	b[0] = 1
	if p.Access(ROCEACCL, true, b, make([]byte, 128)) != 3 || p != before {
		t.Fatal("unsupported profile accepted")
	}
	clear(b)
	access(t, &p, ROCEACCL, true, b)
	if !p.AdaptiveRetransmission {
		t.Fatal("mask")
	}
	b[3] = 1
	access(t, &p, ROCEACCL, true, b)
	if p.AdaptiveRetransmission {
		t.Fatal("clear")
	}
}
