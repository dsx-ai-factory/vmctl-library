// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package qos

import "testing"

func access(t *testing.T, p *Port, id uint16, write bool, in []byte) []byte {
	t.Helper()
	out := make([]byte, RegisterSize(id))
	if status := p.Access(id, write, in, out); status != 0 {
		t.Fatalf("register %x write=%v status=%d", id, write, status)
	}
	return out
}
func request(id uint16) []byte {
	b := make([]byte, RegisterSize(id))
	if id != PCAM && id != QCAM {
		b[1] = 1
	}
	return b
}
func TestLinuxBufferReadModifyWriteAndAtomicValidation(t *testing.T) {
	p := NewPort()
	in := access(t, &p, PBMC, false, request(PBMC))
	if get(in, 80, 16) != 65535 || get(in, 112, 16) != 4096 {
		t.Fatal("missing usable buffer capacity")
	}
	// Linux copies the query, updates network buffers, and retains internal ones.
	put(in, 112, 16, 5000)
	access(t, &p, PBMC, true, in)
	if p.Buffers[0].Size != 5000 || p.Buffers[8].Size != 1024 {
		t.Fatal("incorrect update")
	}
	before := p
	for _, bad := range []string{"oversubscribed", "internal", "threshold", "reserved", "epsb"} {
		t.Run(bad, func(t *testing.T) {
			b := append([]byte(nil), in...)
			switch bad {
			case "oversubscribed":
				put(b, 112, 16, 65535)
			case "internal":
				put(b, 112+8*64, 16, 1025)
			case "threshold":
				put(b, 144, 16, 5001)
			case "reserved":
				b[0] = 1
			case "epsb":
				put(b, 103, 1, 1)
			}
			if p.Access(PBMC, true, b, make([]byte, len(b))) != 3 || p != before {
				t.Fatal("invalid request mutated state")
			}
		})
	}
	mapping := access(t, &p, PPTB, false, request(PPTB))
	mapping[3] = 0x08
	put(mapping, 32, 32, 0x76542210)
	access(t, &p, PPTB, true, mapping)
	if p.PriorityBuffer[3] != 2 || p.PriorityBuffer[4] != 4 {
		t.Fatal("priority mask not honored")
	}
}
func TestMaskedQoSConfigurationAndIsolation(t *testing.T) {
	p := NewPort()
	other := NewPort()
	pause := request(PFCC)
	put(pause, 64, 1, 1)
	put(pause, 96, 1, 1)
	access(t, &p, PFCC, true, pause)
	pfc := request(PFCC)
	put(pfc, 66, 1, 1)
	put(pfc, 98, 1, 1)
	put(pfc, 40, 8, 8)
	put(pfc, 56, 8, 8)
	put(pfc, 72, 8, 8)
	put(pfc, 104, 8, 8)
	access(t, &p, PFCC, true, pfc)
	if !p.PauseTX || !p.PauseRX || p.PFCTX != 8 || p.PFCRX != 8 {
		t.Fatal("pause/PFC masks")
	}
	ets := request(QETCR)
	ets[1] = 0
	put(ets, 64, 1, 1)
	put(ets, 76, 4, 2)
	access(t, &p, QETCR, true, ets)
	if p.Classes[0].Group != 2 || p.Classes[0].Bandwidth != 100 || p.Classes[1].Group != 7 {
		t.Fatal("ETS selector")
	}
	tc := request(QTCT)
	tc[1] = 0
	put(tc, 29, 3, 3)
	put(tc, 61, 3, 5)
	access(t, &p, QTCT, true, tc)
	if p.PriorityTC[3] != 5 {
		t.Fatal("priority TC")
	}
	trust := request(QPTS)
	put(trust, 61, 3, 2)
	access(t, &p, QPTS, true, trust)
	dscp := access(t, &p, QPDPM, false, request(QPDPM))
	put(dscp, 32+46*16, 1, 1)
	put(dscp, 44+46*16, 4, 5)
	access(t, &p, QPDPM, true, dscp)
	if p.DSCP[46] != 5 || p.DSCP[45] != 0 || p.Trust != 2 || other != NewPort() {
		t.Fatal("DSCP/trust or port isolation")
	}
	before := p
	put(dscp, 44+47*16, 4, 9)
	if p.Access(QPDPM, true, dscp, make([]byte, len(dscp))) != 3 || p != before {
		t.Fatal("invalid DSCP mutated prior selected entry")
	}
}
func TestCapabilitiesLengthsPortsAndReservedFields(t *testing.T) {
	p := NewPort()
	for _, id := range []uint16{PCAM, QCAM, QPTS, QETCR, QTCT, QPDPM, PFCC, PPTB, PBMC} {
		in := request(id)
		out := access(t, &p, id, false, in)
		if id == PCAM && (get(out, 179, 1) != 1 || get(out, 180, 1) != 1) {
			t.Fatal("buffer capability bits")
		}
		if id == QCAM && (get(out, 172, 1) != 1 || get(out, 189, 1) != 1) {
			t.Fatal("trust capability bits")
		}
		before := p
		if p.Access(id, false, in[:len(in)-1], out) != 3 {
			t.Fatal("short request")
		}
		in[1] = 2
		if p.Access(id, true, in, out) != 3 || p != before {
			t.Fatalf("unsupported port/group on %x", id)
		}
	}
}

// Linux include/linux/mlx5/device.h uses 0=no limit, 3=100Mb/s, 4=Gb/s.
func TestLinuxRateUnitWireValues(t *testing.T) {
	p := NewPort()
	for _, unit := range []uint64{3, 4, 0} {
		in := request(QETCR)
		put(in, 66, 1, 1)
		put(in, 108, 4, unit)
		if unit != 0 {
			put(in, 112, 16, 200)
		}
		access(t, &p, QETCR, true, in)
		out := access(t, &p, QETCR, false, request(QETCR))
		if get(out, 108, 4) != unit || get(out, 112, 16) != get(in, 112, 16) {
			t.Fatal("rate readback")
		}
	}
	before := p
	for _, unit := range []uint64{1, 2, 5} {
		in := request(QETCR)
		put(in, 66, 1, 1)
		put(in, 108, 4, unit)
		put(in, 112, 16, 1)
		if p.Access(QETCR, true, in, make([]byte, len(in))) != 3 || p != before {
			t.Fatal("reserved rate unit accepted")
		}
	}
}
