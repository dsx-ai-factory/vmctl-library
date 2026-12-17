//go:build !connectx9

// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package functionpeer

import (
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/functioncontrol"
	"github.com/NVIDIA/vmctl/pkg/device"
	"testing"
)

func TestVFGUIDPolicyPrecedesCreationAndFencesStaleSenders(t *testing.T) {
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
	mac := functioncontrol.VFGUIDPolicy{Fields: 3, Node: 0x1a5c03fffe6070a4, Port: 123}
	if err := e.Function(46).SetGUIDPolicy(mac); err != nil {
		t.Fatal(err)
	}
	pump()
	if h.Function(46).DesiredGUID().Node != mac.Node || h.Function(1).DesiredGUID().Node == mac.Node {
		t.Fatal("slot policy not isolated before creation")
	}
	f, err := h.OpenFunction(46)
	if err != nil {
		t.Fatal(err)
	}
	if f.DesiredGUID().Node != mac.Node {
		t.Fatal("new VF lost configured MAC")
	}
	f.Close()
	f, err = h.OpenFunction(46)
	if err != nil {
		t.Fatal(err)
	}
	if f.DesiredGUID().Node != mac.Node {
		t.Fatal("slot reuse lost explicit configuration")
	}
	stale := functioncontrol.VFGUIDPolicy{Function: 46, Fields: 1, Node: 999, Nonce: h.nonce, Revision: 1}.Encode()
	hp.incoming = append(hp.incoming, device.Message{From: "e", Data: stale[:]})
	poll(t, h)
	if f.DesiredGUID().Node != mac.Node {
		t.Fatal("old revision overwrote address")
	}
	fresh := functioncontrol.VFGUIDPolicy{Function: 46, Fields: 1, Node: 888, Nonce: h.nonce, Revision: 2}.Encode()
	hp.incoming = append(hp.incoming, device.Message{From: "intruder", Data: fresh[:]})
	poll(t, h)
	if f.DesiredGUID().Node != mac.Node {
		t.Fatal("foreign sender overwrote address")
	}
	oldNonce := h.nonce
	h.challenge()
	pump()
	fresh = functioncontrol.VFGUIDPolicy{Function: 46, Fields: 1, Node: 888, Nonce: oldNonce, Revision: 99}.Encode()
	hp.incoming = append(hp.incoming, device.Message{From: "e", Data: fresh[:]})
	poll(t, h)
	if f.DesiredGUID().Node != mac.Node {
		t.Fatal("old session overwrote address")
	}
}
