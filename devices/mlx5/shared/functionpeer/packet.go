// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package functionpeer

import (
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/peerpacket"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/statistics"
	"github.com/NVIDIA/vmctl/pkg/device"
)

// Overflow is Ethernet loss, never backpressure on control-message reception.
const packetDepth = 256

var _ [device.MaxMessageSize - peerpacket.HeaderSize - peerpacket.MaxFrame]byte

func (e *Endpoint) SetNotifier(n device.Notifier) { e.notifier = n }
func (e *Endpoint) notify() {
	if e.notifier != nil {
		e.notifier.Notify()
	}
}
func (e *Endpoint) packetEnabled() bool {
	enabled := e.host.Enabled() && e.host.Admin() != 0
	if e.manager {
		enabled = e.gate && e.request != 0 && e.admin != 0
	}
	return e.connected && enabled
}
func (e *Endpoint) packetReady() bool {
	return e.packetEnabled() && (e.receiveReady == nil || e.receiveReady())
}
func (e *Endpoint) SetReceiveReady(f func() bool) { e.receiveReady = f }
func (e *Endpoint) Discard() {
	e.stats.Add(statistics.DiscardDrops, uint64(e.count))
	e.stats.Queue(0)
	for e.count > 0 {
		device.ReleasePacketConsume(e.packets[e.head])
		e.packets[e.head] = nil
		e.head = (e.head + 1) % packetDepth
		e.count--
	}
}
func (e *Endpoint) TryReceive() ([]byte, bool) {
	if !e.packetReady() {
		e.Discard()
		return nil, false
	}
	if e.count == 0 {
		return nil, false
	}
	frame := e.packets[e.head]
	e.packets[e.head] = nil
	e.head = (e.head + 1) % packetDepth
	e.count--
	e.stats.Add(statistics.QueueDelivered, 1)
	e.stats.Queue(uint64(e.count))
	return frame, true
}
func (e *Endpoint) TryTransmit(frame []byte) bool {
	return e.TransmitResult(frame) == device.SendQueued
}
func (e *Endpoint) TransmitResult(frame []byte) (result device.SendResult) {
	defer func() { observeSend(e.stats, result) }()
	if !e.packetEnabled() {
		return device.SendDisconnected
	}
	// Publish grants/revocations before admitting more packet traffic.
	if e.pending != nil {
		e.notify()
		return device.SendFull
	}
	wire := peerpacket.EncodeInto(e.txWire, 0, frame)
	if wire == nil {
		return device.SendInvalid
	}
	e.txWire = wire
	return e.peers.TrySend(e.peer, wire)
}
