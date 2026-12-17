// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package functionpeer

import (
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/functioncontrol"
	"github.com/NVIDIA/vmctl/pkg/device"
	"testing"
)

func TestAdaptivePolicyAuthenticationResetAndBackpressure(t *testing.T) {
	h, e, hp, ep := packetPair(t)
	old := functioncontrol.Message{Kind: functioncontrol.State, Nonce: h.nonce, Enabled: true, Admin: 2, AdaptiveRetry: true}.Encode()
	ep.full = true
	e.SetAdaptiveRetry(true)
	poll(t, e)
	if e.pending == nil || h.AdaptiveRetry() {
		t.Fatal("blocked policy")
	}
	ep.full = false
	poll(t, e)
	poll(t, h)
	if !h.AdaptiveRetry() {
		t.Fatal("policy not delivered")
	}
	e.SetAdaptiveRetry(false)
	poll(t, e)
	poll(t, h)
	if h.AdaptiveRetry() {
		t.Fatal("clear")
	}
	h.Reset()
	poll(t, h)
	poll(t, e)
	poll(t, h)
	hp.incoming = append(hp.incoming, device.Message{From: "e", Data: old[:]})
	forged := functioncontrol.Message{Kind: functioncontrol.State, Nonce: h.nonce, Enabled: true, Admin: 2, AdaptiveRetry: true}.Encode()
	hp.incoming = append(hp.incoming, device.Message{From: "intruder", Data: forged[:]})
	poll(t, h)
	if h.AdaptiveRetry() {
		t.Fatal("stale/forged policy")
	}
	e.SetAdaptiveRetry(true)
	poll(t, e)
	poll(t, h)
	h.Reset()
	if h.AdaptiveRetry() {
		t.Fatal("reset retained policy")
	}
}
