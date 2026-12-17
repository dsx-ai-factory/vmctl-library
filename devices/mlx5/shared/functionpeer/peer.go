// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

// Package functionpeer binds functioncontrol to authorized native attachments.
// All methods run on the PCI frontend event thread. There are no DMA pointers
// or synchronous cross-VM calls in this transport.
package functionpeer

import (
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/functioncontrol"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/introspection"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/mpesw"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/multiport"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/pcccontrol"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/peerpacket"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/statistics"
	"github.com/NVIDIA/vmctl/pkg/device"
)

type Endpoint struct {
	introspection              *introspection.Channel
	checkpointPending          bool
	checkpointVFWaiting        uint64
	checkpointPFWaiting        bool
	coordinatedPeer            *mpesw.Peer
	statistics                 *statistics.Collection
	stats                      *statistics.Counters
	multiport                  [4]*multiport.Wire
	connectX9                  bool
	pcc                        [4]*pcccontrol.Endpoint
	functions                  [64]*Function
	vfTotal, vfCount           uint16
	vfGeneration, vfCountEpoch uint64
	peers                      device.Peers
	manager                    bool
	adaptiveRetry              bool
	txWindow                   bool
	plane                      uint8
	peer                       device.PeerID
	connected                  bool
	members                    []device.PeerInfo
	host                       functioncontrol.Host
	nonce                      uint64
	request                    uint64
	gate                       bool
	admin                      byte
	pending                    *functioncontrol.Message
	notifier                   device.Notifier
	packets                    [packetDepth][]byte
	head, count                int
	txWire                     []byte
	receiveReady               func() bool
	localVport                 functioncontrol.VportSnapshot
	remoteVport                functioncontrol.VportSnapshot
	vportDirty, vportValid     bool
	localVportSet              bool
}

func New(peers device.Peers, manager bool) (*Endpoint, error) {
	return NewPlane(peers, manager, 0)
}

// NewPlane binds one host/ECPF pair within the same native device instance.
// Membership in another plane never grants authority over this endpoint.
func NewPlane(peers device.Peers, manager bool, plane uint8) (*Endpoint, error) {
	return newPlane(peers, manager, plane, false)
}

// NewConnectX9Plane uses CX9's host/ecpf port names and disables VF channels.
func NewConnectX9Plane(peers device.Peers, manager bool, plane uint8) (*Endpoint, error) {
	return newPlane(peers, manager, plane, true)
}
func newPlane(peers device.Peers, manager bool, plane uint8, connectX9 bool) (*Endpoint, error) {
	if plane > 3 || (!connectX9 && plane > 1) {
		return nil, fmt.Errorf("connectx9: unsupported plane %d", plane)
	}
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return nil, err
	}
	n := binary.BigEndian.Uint64(b[:])
	if n == 0 {
		n = 1
	}
	return &Endpoint{connectX9: connectX9, peers: peers, manager: manager, plane: plane, nonce: n, admin: 2}, nil
}
func (e *Endpoint) Enabled() bool { return e.connected && e.host.Enabled() }
func (e *Endpoint) SetEnabled(enabled bool) {
	if !e.manager {
		return
	}
	e.gate = enabled
	if !enabled {
		e.discardVFPackets()
		e.Discard()
	}
	if e.request != 0 {
		m := functioncontrol.Message{Kind: functioncontrol.State, Nonce: e.request, Enabled: enabled, Admin: e.admin, AdaptiveRetry: e.adaptiveRetry, TxWindow: e.txWindow}
		e.pending = &m
	}
}
func (e *Endpoint) challenge() {
	e.resetVFChannels()
	e.vportDirty = true
	e.Discard()
	e.nonce++
	if e.nonce == 0 {
		e.nonce++
	}
	m := e.host.Begin(e.nonce)
	e.pending = &m
}
func (e *Endpoint) Reset() {
	if e.introspection != nil {
		e.introspection.Bind(0)
	}
	e.checkpointPending, e.checkpointPFWaiting, e.checkpointVFWaiting = false, false, 0
	if e.coordinatedPeer != nil {
		e.coordinatedPeer.Reset()
	}
	for _, w := range e.multiport {
		if w != nil {
			w.Reset()
		}
	}
	for _, pcc := range e.pcc {
		if pcc != nil {
			pcc.Reset()
		}
	}
	for _, f := range e.functions {
		if f != nil {
			f.permanentMAC = [6]byte{}
			f.guidPolicy = functioncontrol.VFGUIDPolicy{}
			f.guidDirty = false
			f.macRevision = 0
			f.macDirty = false
		}
	}
	e.resetVFChannels()
	e.host.Revoke()
	e.Discard()
	e.gate = false
	e.admin = 2
	e.adaptiveRetry = false
	e.txWindow = false
	e.request = 0
	e.vportValid = false
	e.vportDirty = true
	e.localVportSet = false
	if e.manager {
		m := functioncontrol.Message{Kind: functioncontrol.Hello}
		e.pending = &m
	} else {
		e.challenge()
	}
}
func (e *Endpoint) Poll() error {
	role := e.peerPort(e.manager, e.plane)
	e.members = device.AppendPeers(e.peers, e.members[:0])
	e.multiportMembership()
	e.coordinatedMembership()
	defer e.pollCoordinated()
	defer e.pollMultiport()
	e.pccMembership()
	defer e.pollPCC()
	var id device.PeerID
	connected := false
	for _, p := range e.members {
		if p.Port != role {
			continue
		}
		if id != "" {
			e.connected, e.vportValid = false, false
			e.host.Revoke()
			e.Discard()
			return fmt.Errorf("connectx9: ambiguous %s attachment", role)
		}
		id, connected = p.ID, p.Connected
	}
	if e.peer != id || e.connected != connected {
		e.peer, e.connected = id, connected
		e.resetVFChannels()
		e.host.Revoke()
		e.Discard()
		e.request = 0
		if !e.checkpointPending {
			e.vportValid = false
		}
		e.vportDirty = true
		e.pending = nil
		if connected {
			if e.manager {
				m := functioncontrol.Message{Kind: functioncontrol.Hello}
				e.pending = &m
			} else {
				e.challenge()
			}
		}
	}
	e.bindIntrospection()
	defer e.pollIntrospection()
	exhausted := true
	for budget := 0; budget < 64; budget++ {
		packet, ok := e.peers.TryReceive()
		if !ok {
			exhausted = false
			break
		}
		if e.coordinatedPeer != nil && e.coordinatedPeer.Receive(string(packet.From), packet.Data) {
			device.ReleasePacketConsume(packet.Data)
			continue
		}
		if e.receivePCC(string(packet.From), packet.Data) {
			device.ReleasePacketConsume(packet.Data)
			continue
		}
		if e.receiveMultiport(string(packet.From), packet.Data) {
			device.ReleasePacketConsume(packet.Data)
			continue
		}
		if !connected || packet.From != id {
			if _, _, valid := peerpacket.Decode(packet.Data); valid {
				e.stats.Add(statistics.RXWrongPeerDrops, 1)
				device.ReleasePacketConsume(packet.Data)
				continue
			}
		}
		if connected && packet.From == id {
			e.bindIntrospection()
			if e.introspection != nil && e.introspection.Receive(packet.Data) {
				device.ReleasePacketConsume(packet.Data)
				continue
			}
			if !e.connectX9 && e.receiveVF(packet.Data) {
				continue
			}
			if fn, frame, valid := peerpacket.Decode(packet.Data); valid {
				if fn == 0 && e.packetReady() && e.count < packetDepth {
					copy(packet.Data, frame)
					e.packets[(e.head+e.count)%packetDepth] = packet.Data[:len(frame)]
					e.count++
					e.stats.Add(statistics.QueueAccepted, 1)
					e.stats.Queue(uint64(e.count))
				} else {
					switch {
					case fn != 0:
						e.stats.Add(statistics.RXUnroutedDrops, 1)
					case !e.packetReady():
						e.stats.Add(statistics.RXLinkDownDrops, 1)
					default:
						e.stats.Add(statistics.QueueFullDrops, 1)
					}
					device.ReleasePacketConsume(packet.Data)
				}
				continue
			}
		}
		if v, valid := functioncontrol.DecodeVport(packet.Data); valid {
			if e.manager && connected && packet.From == id && v.Nonce == e.request {
				e.remoteVport, e.vportValid = v, true
				e.checkpointPFWaiting = false
				e.finishCheckpointReconnect()
			}
			device.ReleasePacketConsume(packet.Data)
			continue
		}
		m, valid := functioncontrol.Decode(packet.Data)
		device.ReleasePacketConsume(packet.Data)
		if !valid || !connected || packet.From != id {
			continue
		}
		if e.manager {
			if m.Kind == functioncontrol.Request {
				if e.request != m.Nonce {
					e.resetVFChannels()
					if !e.checkpointPending {
						e.vportValid = false
					}
				}
				e.request = m.Nonce
				e.SetEnabled(e.gate)
			}
		} else {
			if m.Kind == functioncontrol.Hello {
				e.challenge()
			} else {
				e.host.Apply(m)
				if !e.host.Enabled() || e.host.Admin() == 0 {
					e.discardVFPackets()
					e.Discard()
				}
			}
		}
	}
	if exhausted {
		e.notify()
	}
	if e.pending != nil && connected {
		b := e.pending.Encode()
		switch e.peers.TrySend(id, b[:]) {
		case device.SendQueued:
			e.pending = nil
		case device.SendFull: // Retry on the next runtime transport wake.
		case device.SendDisconnected:
			e.host.Revoke()
			e.Discard()
		default:
			return fmt.Errorf("connectx9: rejected function-control message")
		}
	}
	if !e.manager && connected && e.pending == nil && e.vportDirty && e.localVportSet {
		v := e.localVport
		v.Nonce = e.nonce
		b := v.Encode()
		switch e.peers.TrySend(id, b[:]) {
		case device.SendQueued:
			e.vportDirty = false
		case device.SendFull:
		case device.SendDisconnected:
			e.host.Revoke()
			e.Discard()
		default:
			return fmt.Errorf("connectx9: rejected vport snapshot")
		}
	}
	return e.flushVFChannels()
}
