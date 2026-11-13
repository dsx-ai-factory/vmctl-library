// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package functionpeer

import (
	"fmt"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/multiport"
	"github.com/NVIDIA/vmctl/pkg/device"
)

type SiblingUplink struct {
	endpoint *Endpoint
	wire     *multiport.Wire
}

func (s *SiblingUplink) Epoch() uint64 { return s.wire.Epoch() }
func (s *SiblingUplink) Transmit(p []byte) device.SendResult {
	return s.wire.Send(p, s.endpoint.sendMultiport)
}

func (e *Endpoint) EnableMultiportUplink(deliver func([]byte)) (*SiblingUplink, error) {
	return e.EnableMultiportPeer(e.plane^1, deliver)
}

// EnableMultiportPeer binds one authenticated manager in the same native device.
func (e *Endpoint) EnableMultiportPeer(plane uint8, deliver func([]byte)) (*SiblingUplink, error) {
	limit := uint8(2)
	if e.connectX9 {
		limit = 4
	}
	if e.coordinatedPeer != nil || !e.manager || plane >= limit || plane == e.plane || e.multiport[plane] != nil || deliver == nil {
		return nil, fmt.Errorf("multiport uplink requires a distinct manager peer")
	}
	w, err := multiport.NewWire(deliver)
	if err != nil {
		return nil, err
	}
	e.multiport[plane] = w
	return &SiblingUplink{e, w}, nil
}

func (e *Endpoint) sendMultiport(id string, p []byte) device.SendResult {
	return e.peers.TrySend(device.PeerID(id), p)
}

func (e *Endpoint) multiportMembership() {
	for plane, w := range e.multiport {
		if w == nil {
			continue
		}
		role := e.peerPort(false, uint8(plane))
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
		w.Connect(id)
	}
}

func (e *Endpoint) pollMultiport() {
	for _, w := range e.multiport {
		if w != nil {
			w.Poll(e.sendMultiport)
		}
	}
}
func (e *Endpoint) receiveMultiport(from string, data []byte) bool {
	for plane, w := range e.multiport {
		if w == nil {
			continue
		}
		role := e.peerPort(false, uint8(plane))
		for _, peer := range e.members {
			if string(peer.ID) == from && peer.Port == role {
				return w.Receive(from, data)
			}
		}
	}
	return false
}

func (s *SiblingUplink) TransmitPacket(p multiport.Packet) device.SendResult {
	return s.wire.SendPacket(p, s.endpoint.sendMultiport)
}
func (s *SiblingUplink) SetPacketReceiver(deliver func(multiport.Packet)) {
	s.wire.SetPacketReceiver(deliver)
}

func (s *SiblingUplink) BindRoot(table uint32) *multiport.RootOperation {
	operation := s.wire.BindRoot(table)
	if s.endpoint.notifier != nil {
		s.endpoint.notifier.Notify()
	}
	return operation
}
func (s *SiblingUplink) SetRootReceiver(bind func(uint32, uint64) byte) {
	s.wire.SetRootReceiver(bind)
}
