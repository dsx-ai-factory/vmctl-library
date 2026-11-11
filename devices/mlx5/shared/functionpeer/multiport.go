// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package functionpeer

import (
	"fmt"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/multiport"
	"github.com/NVIDIA/vmctl/pkg/device"
)

type SiblingUplink struct{ endpoint *Endpoint }

func (s *SiblingUplink) Epoch() uint64 { return s.endpoint.multiport.Epoch() }
func (s *SiblingUplink) Transmit(p []byte) device.SendResult {
	return s.endpoint.multiport.Send(p, s.endpoint.sendMultiport)
}

func (e *Endpoint) EnableMultiportUplink(deliver func([]byte)) (*SiblingUplink, error) {
	if !e.manager || e.connectX9 || e.multiport != nil || deliver == nil {
		return nil, fmt.Errorf("multiport uplink requires a BF4 manager")
	}
	w, err := multiport.NewWire(deliver)
	if err != nil {
		return nil, err
	}
	e.multiport = w
	return &SiblingUplink{e}, nil
}

func (e *Endpoint) sendMultiport(id string, p []byte) device.SendResult {
	return e.peers.TrySend(device.PeerID(id), p)
}

func (e *Endpoint) multiportMembership() {
	if e.multiport == nil {
		return
	}
	role := e.peerPort(false, e.plane^1)
	id, count := "", 0
	for _, p := range e.members {
		if p.Port == role {
			count++
			if p.Connected {
				id = string(p.ID)
			}
		}
	}
	if count != 1 {
		id = ""
	}
	e.multiport.Connect(id)
}

func (s *SiblingUplink) TransmitPacket(p multiport.Packet) device.SendResult {
	return s.endpoint.multiport.SendPacket(p, s.endpoint.sendMultiport)
}
func (s *SiblingUplink) SetPacketReceiver(deliver func(multiport.Packet)) {
	s.endpoint.multiport.SetPacketReceiver(deliver)
}

func (s *SiblingUplink) BindRoot(table uint32) *multiport.RootOperation {
	operation := s.endpoint.multiport.BindRoot(table)
	if s.endpoint.notifier != nil {
		s.endpoint.notifier.Notify()
	}
	return operation
}
func (s *SiblingUplink) SetRootReceiver(bind func(uint32, uint64) byte) {
	s.endpoint.multiport.SetRootReceiver(bind)
}
