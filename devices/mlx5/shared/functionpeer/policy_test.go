// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package functionpeer

import (
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/functioncontrol"
	"github.com/NVIDIA/vmctl/pkg/device"
	"testing"
)

func TestAdminPolicyGatesPacketsWithoutRevokingHCA(t *testing.T) {
	h, e, hp, ep := packetPair(t)
	frame := make([]byte, 60)
	old := functioncontrol.Message{Kind: functioncontrol.State, Nonce: h.nonce, Enabled: true, Admin: 2}.Encode()
	if !h.TryTransmit(frame) {
		t.Fatal("initial host TX")
	}
	poll(t, e)
	ep.full = true
	e.SetAdmin(0)
	if e.count != 0 || e.TryTransmit(frame) || !e.gate {
		t.Fatal("manager policy not immediate or revoked HCA")
	}
	poll(t, e)
	if e.pending == nil {
		t.Fatal("lost blocked policy publication")
	}
	ep.full = false
	poll(t, e)
	poll(t, h)
	if !h.Enabled() || h.Admin() != 0 || h.TryTransmit(frame) {
		t.Fatal("host policy changed HCA or admitted packets")
	}
	h.Reset()
	poll(t, h)
	poll(t, e)
	poll(t, h)
	if !h.Enabled() || h.Admin() != 0 {
		t.Fatal("host reset escaped manager policy")
	}
	hp.incoming = append(hp.incoming, device.Message{From: "e", Data: old[:]})
	forged := functioncontrol.Message{Kind: functioncontrol.State, Nonce: h.nonce, Enabled: true, Admin: 1}.Encode()
	hp.incoming = append(hp.incoming, device.Message{From: "intruder", Data: forged[:]})
	poll(t, h)
	if h.Admin() != 0 || h.TryTransmit(frame) {
		t.Fatal("stale/forged policy accepted")
	}
	for _, admin := range []byte{1, 2} {
		e.SetAdmin(admin)
		poll(t, e)
		poll(t, h)
		if !h.Enabled() || h.Admin() != admin || !h.TryTransmit(frame) {
			t.Fatal("restore", admin)
		}
		poll(t, e)
		e.Discard()
	}
	e.SetAdmin(0)
	e.SetEnabled(false)
	poll(t, e)
	poll(t, h)
	e.SetEnabled(true)
	poll(t, e)
	poll(t, h)
	if !h.Enabled() || h.Admin() != 0 || h.TryTransmit(frame) {
		t.Fatal("HCA re-enable erased DOWN policy")
	}
}
