// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package mpesw

import (
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"math"

	"github.com/NVIDIA/vmctl/devices/mlx5/shared/peerpacket"
)

const peerMagic = "MLX5ESW1"
const peerHeader = 32
const packetHeader = 112

// MaxMessageSize includes the switch metadata envelope and maximum Ethernet frame.
const MaxMessageSize = packetHeader + peerpacket.MaxFrame

// Packet carries copied Ethernet and switch metadata between sibling owners.
// Table requests continue at a table owned by the receiver. Delivery requests
// target a receiver-owned vport. The receiver must validate that local resource
// and its current policy before executing the request. No DMA address is sent.
type Packet struct {
	NICGeneration             uint64
	SourceOwner               uint16
	TargetLease               uint64
	Budget                    byte
	FDBRX, FDBTX, TagSet      bool
	NIC                       bool
	SourceVport               uint16
	SourceSQN                 uint32
	Deliver                   bool
	Hops                      byte
	Vport                     uint16
	Table, RegisterB, FlowTag uint32
	Metadata                  [32]byte
	Frame                     []byte
}

// Peer is a nonblocking sibling channel. The native adapter supplies a unique,
// authenticated manager attachment via Connect. Every frame binds both current
// frontend generations; reset, mode change and disconnect invalidate old data.
// All methods and the synchronous delivery callback run on the owning event
// thread. A callback must consume Frame before returning, or copy it.
type Peer struct {
	restoreCheckpoint                           *Checkpoint
	logical                                     [2]uint64
	checkpointAck                               bool
	vportMode                                   *Mode
	mode                                        *Mode
	recoveryEpoch                               uint64
	targets                                     []Target
	remoteTargets                               map[targetKey]uint64
	targetsDirty                                bool
	peer                                        string
	epoch, remoteEpoch                          uint64
	enabled, remoteEnabled, acknowledged, dirty bool
	deliver                                     func(Packet)
	scratch                                     []byte
}

func NewPeer(deliver func(Packet)) (*Peer, error) {
	if deliver == nil {
		return nil, fmt.Errorf("multiport peer requires a local receiver")
	}
	var buf [8]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return nil, err
	}
	epoch := binary.BigEndian.Uint64(buf[:])
	if epoch == 0 || epoch == math.MaxUint64 {
		epoch = 1
	}
	return &Peer{epoch: epoch, deliver: deliver, dirty: true}, nil
}

func (p *Peer) Reset() {
	p.restoreCheckpoint = nil
	p.logical = [2]uint64{}
	p.checkpointAck = false
	// Exhaustion permanently closes this endpoint; never reuse an epoch.
	if p.epoch != 0 {
		p.epoch++
	}
	p.recoveryEpoch = 0
	p.remoteEpoch = 0
	p.remoteTargets = nil
	p.targetsDirty = true
	p.acknowledged, p.dirty = false, true
	p.enabled, p.remoteEnabled = false, false
	if p.mode != nil {
		p.mode.sync()
		if p.vportMode != nil {
			p.vportMode.sync()
		}
	}
}

func (p *Peer) Connect(peer string) {
	if s := p.restoreCheckpoint; s != nil && (peer == "" || peer == s.Peer) {
		p.peer = peer
		p.dirty = true
		return
	}
	if peer == p.peer {
		return
	}
	p.peer, p.remoteEpoch = peer, 0
	p.Reset()
}

func (p *Peer) SetEnabled(enabled bool) bool {
	if p.enabled == enabled {
		return false
	}
	p.Reset()
	p.enabled = enabled
	return true
}

// Ready reports a round-trip session independently of forwarding admission.
func (p *Peer) Ready() bool {
	return p.peer != "" && p.epoch != 0 && p.remoteEpoch != 0 && p.recoveryEpoch == 0 && p.acknowledged
}
func (p *Peer) Enabled() bool { return p.Ready() && p.enabled && p.remoteEnabled }

func (p *Peer) header(kind byte) []byte {
	b := make([]byte, peerHeader)
	copy(b, peerMagic)
	b[8] = kind
	binary.BigEndian.PutUint64(b[16:], p.epoch)
	binary.BigEndian.PutUint64(b[24:], p.remoteEpoch)
	return b
}

// Poll retains control state while the native queue is full. Ethernet traffic
// never queues inside this endpoint or prevents control-message processing.
func (p *Peer) Poll(send func(string, []byte) bool) {
	if s := p.restoreCheckpoint; s != nil {
		if p.peer != "" {
			kind := byte(8)
			if p.remoteEpoch != 0 {
				kind = 9
			}
			b := append(p.header(kind), make([]byte, 16)...)
			if p.enabled {
				b[9] = 1
			}
			binary.BigEndian.PutUint64(b[32:], s.Local)
			binary.BigEndian.PutUint64(b[40:], s.Remote)
			send(p.peer, b)
		}
		return
	}
	if p.checkpointAck {
		p.dirty = true
		p.checkpointAck = false
	}

	defer p.pollTargets(send)
	if p.vportMode != nil {
		defer p.vportMode.poll(send)
	}
	if p.mode != nil {
		defer p.mode.poll(send)
	}
	if !p.dirty || p.peer == "" || p.epoch == 0 {
		return
	}
	b := p.header(1)
	if p.recoveryEpoch != 0 {
		binary.BigEndian.PutUint64(b[24:], p.recoveryEpoch)
	}
	if p.enabled {
		b[9] = 1
	}
	if send(p.peer, b) {
		p.dirty = false
	}
}

func (p *Peer) Receive(from string, wire []byte) bool {
	if len(wire) < 8 || string(wire[:8]) != peerMagic {
		return false
	}
	if from == "" || from != p.peer || len(wire) < peerHeader || !zero(wire[10:16]) || p.epoch == 0 {
		return true
	}
	epoch, echo := binary.BigEndian.Uint64(wire[16:]), binary.BigEndian.Uint64(wire[24:])
	if epoch == 0 {
		return true
	}
	if wire[8] == 8 || wire[8] == 9 {
		if p.restoreCheckpoint != nil {
			p.receiveCheckpoint(from, wire)
			if p.restoreCheckpoint == nil {
				p.checkpointAck = true
			}
		} else if len(wire) == peerHeader+16 && epoch == p.remoteEpoch && echo == p.epoch {
			p.checkpointAck = true
		}
		return true
	}
	if p.restoreCheckpoint != nil {
		if wire[8] != 1 || len(wire) != peerHeader || p.remoteEpoch == 0 || epoch != p.remoteEpoch || echo != p.epoch {
			return true
		}
		p.restoreCheckpoint = nil
	}
	if wire[8] == 1 {
		if len(wire) != peerHeader || wire[9] > 1 {
			return true
		}
		// Peer IDs may survive a process restart whose random epoch is lower.
		// Probe that epoch with a newly minted local generation first. No old
		// frame/state can echo this generation, so accepting the response does
		// not reopen the previous session or its target inventory.
		if epoch < p.remoteEpoch {
			p.logical = [2]uint64{}
			if p.recoveryEpoch != epoch || echo != p.epoch {
				if p.recoveryEpoch != epoch {
					p.epoch++
					p.recoveryEpoch = epoch
					p.acknowledged = false
					p.remoteTargets = nil
					p.targetsDirty = true
				}
				p.dirty = true
				if p.mode != nil {
					p.mode.sync()
					if p.vportMode != nil {
						p.vportMode.sync()
					}
				}
				return true
			}
		}
		enabled := wire[9] != 0
		if epoch == p.remoteEpoch && enabled != p.remoteEnabled {
			return true
		}
		recovering := p.recoveryEpoch != 0
		p.recoveryEpoch = 0
		if epoch != p.remoteEpoch {
			p.logical = [2]uint64{}
			p.remoteTargets = nil
			p.targetsDirty = true
		}
		ack := echo == p.epoch
		if recovering || epoch != p.remoteEpoch || ack != p.acknowledged {
			p.dirty = true
		}
		p.remoteEpoch, p.remoteEnabled, p.acknowledged = epoch, enabled, ack
		if p.mode != nil {
			p.mode.sync()
			if p.vportMode != nil {
				p.vportMode.sync()
			}
		}
		return true
	}
	if wire[8] == 6 || wire[8] == 7 {
		if p.vportMode != nil {
			p.vportMode.receive(wire)
		}
		return true
	}
	if wire[8] == 4 || wire[8] == 5 {
		if p.mode != nil {
			p.mode.receive(wire)
		}
		return true
	}
	if wire[8] == 3 {
		p.receiveTargets(wire)
		return true
	}
	if wire[8] != 2 || wire[9] != 0 || !p.Enabled() || epoch != p.remoteEpoch || echo != p.epoch || len(wire) < packetHeader+14 || len(wire) > packetHeader+peerpacket.MaxFrame {
		return true
	}
	b := wire[peerHeader:packetHeader]
	if b[0] > 1 || b[1] > 8 || !zero(b[76:]) || b[50] > 64 || b[51]&^byte(15) != 0 || int(binary.BigEndian.Uint16(b[48:])) != len(wire)-packetHeader {
		return true
	}
	packet := Packet{NICGeneration: binary.BigEndian.Uint64(b[68:]), NIC: b[51]&4 != 0, SourceOwner: binary.BigEndian.Uint16(b[66:]), TargetLease: binary.BigEndian.Uint64(b[56:]), Budget: b[50], FDBRX: b[51]&1 != 0, FDBTX: b[51]&8 != 0, TagSet: b[51]&2 != 0, SourceVport: binary.BigEndian.Uint16(b[64:]), SourceSQN: binary.BigEndian.Uint32(b[52:]), Deliver: b[0] == 1, Hops: b[1], Vport: binary.BigEndian.Uint16(b[2:]), Table: binary.BigEndian.Uint32(b[4:]), RegisterB: binary.BigEndian.Uint32(b[8:]), FlowTag: binary.BigEndian.Uint32(b[12:]), Frame: wire[packetHeader:]}
	if !validPacket(packet) {
		return true
	}

	copy(packet.Metadata[:], b[16:48])
	p.deliver(packet)
	return true
}

func (p *Peer) Send(packet Packet, send func(string, []byte) bool) bool {
	if !p.Enabled() || !validPacket(packet) {
		return false
	}

	size := packetHeader + len(packet.Frame)
	if cap(p.scratch) < size {
		p.scratch = make([]byte, size)
	} else {
		p.scratch = p.scratch[:size]
	}
	b := p.scratch
	clear(b[:packetHeader])
	copy(b, peerMagic)
	b[8] = 2
	binary.BigEndian.PutUint64(b[16:], p.epoch)
	binary.BigEndian.PutUint64(b[24:], p.remoteEpoch)
	if packet.Deliver {
		b[32] = 1
	}
	b[33] = packet.Hops
	binary.BigEndian.PutUint16(b[34:], packet.Vport)
	binary.BigEndian.PutUint32(b[36:], packet.Table)
	binary.BigEndian.PutUint32(b[40:], packet.RegisterB)
	binary.BigEndian.PutUint32(b[44:], packet.FlowTag)
	copy(b[48:80], packet.Metadata[:])
	binary.BigEndian.PutUint16(b[80:], uint16(len(packet.Frame)))
	b[82] = packet.Budget
	if packet.FDBRX {
		b[83] |= 1
	}
	if packet.FDBTX {
		b[83] |= 8
	}
	if packet.TagSet {
		b[83] |= 2
	}
	if packet.NIC {
		b[83] |= 4
	}
	binary.BigEndian.PutUint32(b[84:], packet.SourceSQN)
	binary.BigEndian.PutUint64(b[88:], packet.TargetLease)
	binary.BigEndian.PutUint16(b[96:], packet.SourceVport)
	binary.BigEndian.PutUint16(b[98:], packet.SourceOwner)
	binary.BigEndian.PutUint64(b[100:], packet.NICGeneration)
	copy(b[packetHeader:], packet.Frame)
	return send(p.peer, b)
}

// Session identifies logical forwarding authority. During checkpoint reconnect
// it retains the captured lease while Send continues to reject all traffic.
func (p *Peer) Session() (uint64, uint64) {
	if p.restoreCheckpoint != nil || p.Enabled() && p.logical[0] != 0 {
		return p.logical[0], p.logical[1]
	}
	if !p.Enabled() {
		return 0, 0
	}
	return p.epoch, p.remoteEpoch
}

func validPacket(p Packet) bool {
	if p.FDBRX && p.FDBTX || p.Budget > 64 || p.Hops > 8 || len(p.Frame) < 14 || len(p.Frame) > peerpacket.MaxFrame || p.FlowTag > 0xffffff || p.SourceSQN > 0xffffff || p.TargetLease == 0 || p.SourceOwner != 2 && p.SourceOwner != 4 {
		return false
	}
	if p.NIC != (p.NICGeneration != 0) || p.NIC && (!p.Deliver || p.Vport != 0xfffe) {
		return false
	}
	if p.Deliver {
		return p.Table == 0
	}
	return p.Table != 0 && p.Table <= 0xffffff && p.Budget != 0
}
