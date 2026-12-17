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

func TestPeerDropAccounting(t *testing.T) {
	h, e, hp, _ := packetPair(t)
	counters := &statistics.Collection{}
	h.SetStatistics(counters)
	frame := bytes.Repeat([]byte{1}, 64)
	for range packetDepth + 3 {
		if !e.TryTransmit(frame) {
			t.Fatal("send")
		}
	}
	for range 5 {
		poll(t, h)
	}
	s := counters.Snapshot()["peer/pf"]
	if s["queue_accepted"] != packetDepth || s["queue_full_drops"] != 3 || s["queue_depth"] != packetDepth {
		t.Fatal(s)
	}
	p, ok := h.TryReceive()
	if !ok {
		t.Fatal("missing receive")
	}
	device.ReleasePacketConsume(p)
	h.Discard()
	hp.incoming = append(hp.incoming, device.Message{From: "intruder", Data: peerpacket.Encode(0, frame)}, device.Message{From: "e", Data: peerpacket.Encode(7, frame)})
	poll(t, h)
	h.SetReceiveReady(func() bool { return false })
	if !e.TryTransmit(frame) {
		t.Fatal("send while receive disabled")
	}
	poll(t, h)
	s = counters.Snapshot()["peer/pf"]
	for name, want := range map[string]uint64{"queue_delivered": 1, "discard_drops": packetDepth - 1, "queue_depth": 0, "rx_wrong_peer_drops": 1, "rx_unrouted_drops": 1, "rx_link_down_drops": 1} {
		if s[name] != want {
			t.Fatalf("%s=%d want %d: %v", name, s[name], want, s)
		}
	}
}

func TestPeerBackpressureIsNotPacketLoss(t *testing.T) {
	collection := &statistics.Collection{}
	c := collection.Group("peer")
	for _, r := range []device.SendResult{device.SendFull, device.SendDisconnected, device.SendInvalid, device.SendQueued} {
		observeSend(c, r)
	}
	s := collection.Snapshot()["peer"]
	if s["queue_full_rejections"] != 1 || s["tx_disconnected_waits"] != 1 || s["tx_invalid_rejections"] != 1 || s["tx_packets"] != 1 || s["queue_full_drops"] != 0 || s["blocked"] != 0 {
		t.Fatal(s)
	}
}
