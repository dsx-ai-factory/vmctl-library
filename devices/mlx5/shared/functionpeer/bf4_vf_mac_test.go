//go:build !connectx9

// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package functionpeer

import (
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/functioncontrol"
	"github.com/NVIDIA/vmctl/pkg/device"
	"testing"
)

func TestVFMACPolicyPrecedesCreationAndFencesStaleSenders(t *testing.T) {
	h, e, hp, _ := packetPair(t)
	for _, v := range []*Endpoint{h, e} {
		if err := v.SetVFCapacity(46); err != nil {
			t.Fatal(err)
		}
	}
	pump := func() {
		for range 4 {
			poll(t, h)
			poll(t, e)
		}
	}
	pump()
	mac := [6]byte{2, 4, 3, 2, 1, 46}
	if err := e.Function(46).SetMAC(mac); err != nil {
		t.Fatal(err)
	}
	pump()
	if h.Function(46).DesiredMAC() != mac || h.Function(1).DesiredMAC() == mac {
		t.Fatal("slot policy not isolated before creation")
	}
	f, err := h.OpenFunction(46)
	if err != nil {
		t.Fatal(err)
	}
	if f.DesiredMAC() != mac {
		t.Fatal("new VF lost configured MAC")
	}
	f.Close()
	f, err = h.OpenFunction(46)
	if err != nil {
		t.Fatal(err)
	}
	if f.DesiredMAC() != mac {
		t.Fatal("slot reuse lost explicit configuration")
	}
	stale := functioncontrol.VFMACPolicy{Function: 46, MAC: [6]byte{2, 9, 9, 9, 9, 9}, Nonce: h.nonce, Revision: 1}.Encode()
	hp.incoming = append(hp.incoming, device.Message{From: "e", Data: stale[:]})
	poll(t, h)
	if f.DesiredMAC() != mac {
		t.Fatal("old revision overwrote address")
	}
	fresh := functioncontrol.VFMACPolicy{Function: 46, MAC: [6]byte{2, 8, 8, 8, 8, 8}, Nonce: h.nonce, Revision: 2}.Encode()
	hp.incoming = append(hp.incoming, device.Message{From: "intruder", Data: fresh[:]})
	poll(t, h)
	if f.DesiredMAC() != mac {
		t.Fatal("foreign sender overwrote address")
	}
	oldNonce := h.nonce
	h.challenge()
	pump()
	fresh = functioncontrol.VFMACPolicy{Function: 46, MAC: [6]byte{2, 8, 8, 8, 8, 8}, Nonce: oldNonce, Revision: 99}.Encode()
	hp.incoming = append(hp.incoming, device.Message{From: "e", Data: fresh[:]})
	poll(t, h)
	if f.DesiredMAC() != mac {
		t.Fatal("old session overwrote address")
	}
}
