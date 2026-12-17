// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package qos

import "testing"

func TestAdaptiveRoutingForceConfiguration(t *testing.T) {
	p := NewPort()
	in, out := make([]byte, 128), make([]byte, 128)
	if st := p.Access(ROCEACCL, false, in, out); st != 0 || out[3]&0x20 == 0 || out[7]&0x20 != 0 {
		t.Fatal("default/query", st)
	}
	// DMS sets only the value through MFT. MFT copies query selectors to SET.
	copy(in, out)
	in[7] |= 0x20
	if st := p.Access(ROCEACCL, true, in, out); st != 0 || !p.AdaptiveRoutingForce || out[7]&0x20 == 0 || out[3]&0x20 != 0 {
		t.Fatal("read/modify/write", st)
	}
	clear(in)
	if st := p.Access(ROCEACCL, true, in, out); st != 0 || !p.AdaptiveRoutingForce {
		t.Fatal("masked clear changed policy")
	}
	in[3] = 0x20
	in[9] = 0x20 // Reserved probe mode must prevent every mutation.
	before := p
	if st := p.Access(ROCEACCL, true, in, out); st != 3 || p != before {
		t.Fatal("non-atomic rejection", st)
	}
	in[9] = 0
	if st := p.Access(ROCEACCL, true, in, out); st != 0 || p.AdaptiveRoutingForce {
		t.Fatal("selected clear", st)
	}
	in[7] = 0x20
	if st := p.Access(ROCEACCL, false, in, out); st != 0 || p.AdaptiveRoutingForce || out[7]&0x20 != 0 {
		t.Fatal("GET mutated state", st)
	}
}
