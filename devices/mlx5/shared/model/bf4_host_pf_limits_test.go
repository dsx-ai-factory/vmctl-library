//go:build !connectx9

// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"testing"
)

// A BlueField-4 host PF bounds its NIC queues and receive steering by its completion vectors and advertises those
// limits; a plain function and the DPU's embedded manager keep theirs.
func TestBF4HostPFObjectLimitsScaleWithVectors(t *testing.T) {
	host, _ := newTestModel(t)
	host.ConfigureFunction(false, true, 9, func(bool) {})
	if !host.hostPF() {
		t.Fatal("a managed, non-embedded PF is the host PF")
	}
	for kind, want := range map[uint16]uint32{
		0x400: 1 + 2*MSIXVectors*5, 0x904: 2 * MSIXVectors * 4, 0x908: 1 + 2*MSIXVectors,
		0x900: 11 + 1 + 2*MSIXVectors, 0x916: 1 + 1 + 2*MSIXVectors,
	} {
		if got := host.objectLimit(kind); got < want {
			t.Fatalf("object %#x: limit %d < %d", kind, got, want)
		}
	}
	for name, kind := range map[string]uint16{
		"log_max_cq": 0x400, "log_max_sq": 0x904, "log_max_rq": 0x908, "log_max_tir": 0x900, "log_max_rqt": 0x916,
	} {
		if got, limit := get(host.caps[:], "cmd_hca_cap", name), host.objectLimit(kind); uint32(1)<<got != limit || got <= 6 {
			t.Fatalf("%s advertises %d, limit %d", name, got, limit)
		}
	}
	plain, _ := newTestModel(t)
	manager, _ := newTestModel(t)
	manager.ConfigureFunction(true, true, 9, func(bool) {})
	for _, other := range []*Model{plain, manager} {
		if other.hostPF() {
			t.Fatal("not a host PF")
		}
		if got := other.objectLimit(0x400); got != 64 {
			t.Fatalf("CQ limit %d escaped the host PF", got)
		}
	}
	// The manager reports the host PF slot's limits before the host boots, and keeps a host VF slot's defaults.
	pfSlot := manager.hostSlotMaximumCaps()
	if got, want := get(pfSlot[:], "cmd_hca_cap", "log_max_cq"), get(host.caps[:], "cmd_hca_cap", "log_max_cq"); got != want {
		t.Fatalf("host PF slot log_max_cq %d, want %d", got, want)
	}
	manager.remoteVFNumber = 1
	vfSlot := manager.hostSlotMaximumCaps()
	if got := get(vfSlot[:], "cmd_hca_cap", "log_max_cq"); got != 6 {
		t.Fatalf("host VF slot log_max_cq %d, want 6", got)
	}
}

// A 16-CPU host's mlx5e needs 16 channels of five CQs plus a drop CQ, and an MTU change briefly doubles the channels:
// 161 CQs, where the default limit of 64 failed CREATE_CQ with "no resources" (status 0xf) at the 65th.
func TestBF4HostPFCreatesCQsForSixteenCPUs(t *testing.T) {
	m, _ := newTestModel(t)
	m.ConfigureFunction(false, true, 9, func(bool) {})
	eq := createTestEQ(t, m)
	const want = 2*16*5 + 1
	for n := 0; n < want; n++ {
		in := make([]byte, 280)
		ctx := in[16:80]
		for name, value := range map[string]uint64{
			"log_cq_size": 2, "uar_page": 2, "c_eqn_or_apu_element": uint64(eq), "dbr_addr": uint64(0x30000 + n*8),
		} {
			set(ctx, "cqc", name, value)
		}
		binary.BigEndian.PutUint64(in[272:], 0x40000)
		if out := firmware(t, m, 0x400, in, 16); out[0] != 0 {
			t.Fatalf("CREATE_CQ %d of %d: status %#x", n+1, want, out[0])
		}
	}
	if len(m.cqs) != want {
		t.Fatalf("%d CQs, want %d", len(m.cqs), want)
	}
}
