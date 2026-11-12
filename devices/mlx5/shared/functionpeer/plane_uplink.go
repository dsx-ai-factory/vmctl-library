// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package functionpeer

import (
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/peerpacket"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/statistics"
	"github.com/NVIDIA/vmctl/pkg/device"
)

// CX9 has no VF channels. Channel 63 is terminal Ethernet delivery between
// manager siblings only; a host endpoint never gains access to this channel.
const planeUplinkChannel = 63

func (e *Endpoint) SetPlaneUplinkReceiver(receive func([]byte)) {
	if e.connectX9 && e.manager {
		e.planeReceiver = receive
	}
}

func (e *Endpoint) planePeer(plane uint8) device.PeerID {
	if plane > 3 || plane == e.plane {
		return ""
	}
	role := e.peerPort(false, plane)
	var id device.PeerID
	count := 0
	for _, p := range e.members {
		if p.Port == role {
			count++
			if p.Connected {
				id = p.ID
			}
		}
	}
	if count != 1 {
		return ""
	}
	return id
}

func (e *Endpoint) TransmitPlaneUplink(plane uint8, frame []byte) device.SendResult {
	if !e.connectX9 || !e.manager || e.planeReceiver == nil || !e.gate {
		return device.SendDisconnected
	}
	id := e.planePeer(plane)
	if id == "" {
		return device.SendDisconnected
	}
	wire := peerpacket.EncodeInto(e.planeWire, planeUplinkChannel, frame)
	if wire == nil {
		return device.SendInvalid
	}
	e.planeWire = wire
	return e.peers.TrySend(id, wire)
}

func (e *Endpoint) receivePlaneUplink(from device.PeerID, wire []byte) bool {
	if !e.connectX9 {
		return false
	}
	channel, frame, valid := peerpacket.Decode(wire)
	if !valid || channel != planeUplinkChannel {
		return false
	}
	if e.manager && e.planeReceiver != nil && e.gate && from != "" {
		for plane := uint8(0); plane < 4; plane++ {
			if e.planePeer(plane) == from {
				e.planeReceiver(frame)
				return true
			}
		}
	}
	e.stats.Add(statistics.RXWrongPeerDrops, 1)
	return true
}
