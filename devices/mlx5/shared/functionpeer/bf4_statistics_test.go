//go:build !connectx9

// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package functionpeer

import (
	"bytes"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/peerpacket"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/statistics"
	"github.com/NVIDIA/vmctl/pkg/device"
	"testing"
)

func TestVFDropReasons(t *testing.T) {
	h, e, _, ep := packetPair(t)
	c := &statistics.Collection{}
	e.SetStatistics(c)
	for _, p := range []*Endpoint{h, e} {
		if err := p.SetVFCapacity(1); err != nil {
			t.Fatal(err)
		}
	}
	h.SetVFCount(1)
	f, err := h.OpenFunction(1)
	if err != nil {
		t.Fatal(err)
	}
	for range 4 {
		poll(t, h)
		poll(t, e)
	}
	remote := e.Function(1)
	frame := bytes.Repeat([]byte{1}, 64)
	for range packetDepth + 1 {
		ep.incoming = append(ep.incoming, device.Message{From: "h", Data: peerpacket.EncodeEpochInto(nil, 1, f.generation, frame)})
	}
	for range 5 {
		poll(t, e)
	}
	ep.incoming = append(ep.incoming, device.Message{From: "h", Data: peerpacket.EncodeEpochInto(nil, 1, f.generation+1, frame)})
	poll(t, e)
	remote.Discard()
	remote.SetReceiveReady(func() bool { return false })
	ep.incoming = append(ep.incoming, device.Message{From: "h", Data: peerpacket.EncodeEpochInto(nil, 1, f.generation, frame)})
	poll(t, e)
	s := c.Snapshot()["peer/vf/1"]
	for name, want := range map[string]uint64{"queue_accepted": packetDepth, "queue_full_drops": 1, "rx_stale_generation_drops": 1, "rx_link_down_drops": 1, "discard_drops": packetDepth, "queue_depth": 0} {
		if s[name] != want {
			t.Fatalf("%s=%d want %d: %v", name, s[name], want, s)
		}
	}
}
