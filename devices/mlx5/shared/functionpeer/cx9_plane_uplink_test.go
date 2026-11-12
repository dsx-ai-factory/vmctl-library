//go:build connectx9

// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0
package functionpeer

import (
	"bytes"
	"fmt"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/peerpacket"
	"github.com/NVIDIA/vmctl/pkg/device"
	"testing"
)

func TestPlaneUplinkSiblingDelivery(t *testing.T) {
	for plane := uint8(1); plane < 4; plane++ {
		t.Run(fmt.Sprint(plane), func(t *testing.T) {
			a := &bus{self: "a", members: []device.PeerInfo{{ID: "b", Port: fmt.Sprintf("ecpf%d", plane), Connected: true}}}
			b := &bus{self: "b", members: []device.PeerInfo{{ID: "a", Port: "ecpf", Connected: true}}}
			a.target = b
			b.target = a
			source, _ := NewConnectX9Plane(a, true, 0)
			target, _ := NewConnectX9Plane(b, true, plane)
			frame := make([]byte, 64)
			frame[0] = 2
			received := 0
			source.SetPlaneUplinkReceiver(func([]byte) { t.Fatal("wrong wire") })
			target.SetPlaneUplinkReceiver(func(p []byte) {
				received++
				if !bytes.Equal(p, frame) {
					t.Fatal("frame changed")
				}
			})
			source.SetEnabled(true)
			target.SetEnabled(true)
			source.Poll()
			target.Poll()
			if source.TransmitPlaneUplink(plane, frame) != device.SendQueued {
				t.Fatal("send failed")
			}
			target.Poll()
			if received != 1 {
				t.Fatal("missing delivery")
			}
			// A host cannot inject terminal output, even with the right channel number.
			b.members[0].Port = "host"
			b.incoming = append(b.incoming, device.Message{From: "a", Data: peerpacket.Encode(63, frame)})
			target.Poll()
			if received != 1 {
				t.Fatal("host injection accepted")
			}
			a.members = append(a.members, device.PeerInfo{ID: "duplicate", Port: fmt.Sprintf("ecpf%d", plane), Connected: true})
			source.Poll()
			if source.TransmitPlaneUplink(plane, frame) != device.SendDisconnected {
				t.Fatal("ambiguous plane accepted")
			}
		})
	}
}
