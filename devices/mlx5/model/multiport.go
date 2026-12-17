// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package model

import (
	"encoding/binary"
	"fmt"
	"time"

	"github.com/NVIDIA/vmctl/devices/mlx5/internal/statistics"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/mpesw"
	"github.com/NVIDIA/vmctl/pkg/device"
)

const deferLAG = mpesw.Pending

// Outside the 16-bit local vport namespace.
const peerWire = 1 << 16

type lagCommand struct {
	rootID     uint32
	generation uint64
	session    [2]uint64
	address    uint64
	descriptor [commandStride]byte
	eqs        uint32
	deadline   time.Time
}

type multiportSwitch struct {
	vport                *mpesw.Mode
	nicToken             uint64
	m                    *Model
	peers                device.Peers
	id                   device.PeerID
	secondary            bool
	peer                 *mpesw.Peer
	mode                 *mpesw.Mode
	control              *mpesw.Controller
	pending              *lagCommand
	retry                *time.Timer
	generation           uint64
	root                 uint32
	rootLease, nextLease uint64
	sfLease              [MaxSFs]uint64
	staleReported        bool
	dirty                bool
	receiveErr           error
}

func (m *Model) ConfigureMultiport(peers device.Peers, secondary bool) error {
	if m.enabled || m.multi != nil || m.parent != nil || peers == nil {
		return fmt.Errorf("multiport requires an inactive DPU PF and sibling transport")
	}
	x := &multiportSwitch{m: m, peers: peers, secondary: secondary}
	role := "dpu-b"
	if secondary {
		role = "dpu"
	}
	for _, p := range peers.List() {
		if p.Port == role {
			if x.id != "" {
				return fmt.Errorf("duplicate sibling port %s", role)
			}
			x.id = p.ID
		}
	}
	if x.id == "" {
		return fmt.Errorf("missing sibling port %s", role)
	}
	var err error
	x.peer, err = mpesw.NewPeer(x.receive)
	if err != nil {
		return err
	}
	x.mode, err = x.peer.ConfigureMode(!secondary, func(native bool) byte {
		if !m.initialized || !m.enabled || !m.embedded || x.generation == ^uint64(0) {
			return 4
		}
		x.generation++
		x.staleReported = false
		x.dirty = true
		return 0
	}, func() { x.root = 0; x.dirty = true })
	if err != nil {
		return err
	}
	x.vport, err = x.peer.ConfigureVportMode(!secondary, func(token uint64) byte {
		if !x.active() || token == 0 {
			return 4
		}
		x.nicToken = token
		return 0
	}, func() { x.nicToken = 0 })
	if err != nil {
		return err
	}
	if !secondary {
		x.control = mpesw.New(mpesw.NewSharedBackend(x.mode, x.vport))
	}
	m.multi = x
	m.caps = m.maximumCaps()
	return nil
}
func (x *multiportSwitch) localID() uint16 {
	if x.secondary {
		return MaxVFs + 3
	}
	return MaxVFs + 2
}
func (x *multiportSwitch) active() bool               { return x != nil && x.peer.Enabled() && x.mode.Active() }
func (x *multiportSwitch) ownsPeer(owner uint16) bool { return x.active() && owner == x.localID()^1 }
func (x *multiportSwitch) reset() {
	if x.retry != nil {
		x.retry.Stop()
		x.retry = nil
	}
	x.pending = nil
	x.m.egressRoots = nil
	if x.control != nil {
		x.control.Reset()
	} else {
		x.peer.Reset()
	}
}
func (x *multiportSwitch) wake() {
	if x.m.notifier != nil && x.retry == nil {
		x.retry = time.AfterFunc(10*time.Millisecond, x.m.notifier.Notify)
	}
}
func (x *multiportSwitch) send(to string, data []byte) bool {
	result := x.peers.TrySend(device.PeerID(to), data)
	if result == device.SendFull {
		x.wake()
	}
	return result == device.SendQueued
}

// The shared protocol numbers planes 2 and 4 independently of guest VHCA IDs.
func (x *multiportSwitch) plane() uint16 {
	if x.secondary {
		return 4
	}
	return 2
}

// Linux pairs the eSwitches before CREATE_LAG. Its peer-miss destination
// is the fixed sibling manager, independent of any transient SF or wire rule.
func (x *multiportSwitch) bindPeer(e *flowEntry, uid uint16, kind byte, owner uint16, dst uint32) bool {
	if x == nil || (kind != 4 && kind != 2) || owner != x.localID()^1 {
		return false
	}
	if uid == 0 && kind == 4 && dst == 0xfffe {
		e.kernelPeerMiss = true
		return true
	}
	if !x.peer.Enabled() {
		return false
	}
	if dst != 0xffff && dst != 0xfffe && dst != 0 {
		if dst < SFBaseID || dst >= SFBaseID+MaxSFs {
			return false
		}
		e.peerSFLease = x.peer.Target(true, dst)
		if e.peerSFLease == 0 {
			return false
		}
	}
	e.wireGeneration = x.generation
	if !x.active() {
		if uid != 0 || x.generation == ^uint64(0) {
			return false
		}
		e.wireGeneration++
	}
	e.wireSession[0], e.wireSession[1] = x.peer.Session()
	return true
}
func (x *multiportSwitch) sendFrame(frame []byte, e *flowEntry, match [512]byte, evaluation *flowEvaluation) bool {
	if !x.active() {
		return false
	}
	a, b := x.peer.Session()
	if !(e.kernelPeerMiss && e.destination == peerWire|0xfffe) && (e.wireGeneration != x.generation || e.wireSession != [2]uint64{a, b}) {
		return x.stale(e, "session or activation")
	}
	port := uint16(e.destination & 0xffff)
	lease := x.peer.Target(true, uint32(port))
	if e.peerSFLease != 0 && lease != e.peerSFLease {
		return x.stale(e, "SF lease")
	}
	p := mpesw.Packet{Deliver: true, Vport: port, SourceOwner: x.plane(), TargetLease: lease, Frame: frame, RegisterB: evaluation.registerB, FlowTag: evaluation.flowTag, Hops: 1}
	copy(p.Metadata[:], match[208:240])
	return x.peer.Send(p, x.send)
}
func (x *multiportSwitch) stale(e *flowEntry, reason string) bool {
	if !x.staleReported && x.m.ResourceTrace != nil {
		x.staleReported = true
		x.m.tracePacketDrop(fmt.Errorf("stale multiport %s for vport %d (rule generation %d, active %d)", reason, uint16(e.destination), e.wireGeneration, x.generation))
	}
	return false
}
func (x *multiportSwitch) receive(p mpesw.Packet) {
	if x.receiveErr != nil {
		return
	}
	if !p.Deliver {
		if !x.active() || x.secondary || p.SourceOwner != 4 || p.Hops != 1 || p.NIC || p.Budget != 64 {
			return
		}
		ft := x.m.tables[p.Table]
		if ft == nil || ft.owner != 0 || ft.kind != 4 || ft.lease != p.TargetLease {
			return
		}
		packet := switchPacket{source: p.SourceVport, sqn: p.SourceSQN, frame: p.Frame, metadata: &p.Metadata, registerB: p.RegisterB, flowTag: p.FlowTag}
		match := switchMatch(packet)
		set(match[64:], "fte_match_set_misc", "source_eswitch_owner_vhca_id", uint64(x.localID()^1))
		_, x.receiveErr = x.m.forwardFromTable(&packet, match, p.Table)
		return
	}
	if p.NIC && (x.secondary || !x.vport.Active() || x.nicToken != p.NICGeneration) {
		return
	}
	lease := x.generation
	if p.Vport != 0xffff && p.Vport != 0xfffe && p.Vport != 0 {
		if p.Vport < SFBaseID || p.Vport >= SFBaseID+MaxSFs {
			return
		}
		lease = x.sfLease[p.Vport-SFBaseID]
	}
	if !x.active() || p.Hops != 1 || p.SourceOwner != 6-x.plane() || lease == 0 || p.TargetLease != lease || !x.m.switchVportExists(p.Vport) {
		x.m.stats.Add(statistics.SwitchUnavailable, 1)
		return
	}
	packet := switchPacket{frame: p.Frame, source: p.SourceVport, metadata: &p.Metadata, aggregated: p.NIC}
	ev := flowEvaluation{frame: p.Frame, registerB: p.RegisterB, flowTag: p.FlowTag}
	_, x.receiveErr = x.m.deliverSwitch(packet, &flowEntry{destination: uint32(p.Vport)}, switchMatch(packet), &ev)
}
func isLAG(in []byte) bool {
	op := binary.BigEndian.Uint16(in)
	return op >= mpesw.Create && op <= mpesw.DestroyVport
}
func (x *multiportSwitch) command(in, out []byte) byte {
	if x.control == nil {
		return 2
	}
	if !x.m.enabled || !x.m.initialized || !x.m.embedded {
		return 4
	}
	if x.pending != nil {
		return 6
	}
	if len(out) != 16 {
		return 0x51
	}
	if uid := binary.BigEndian.Uint16(in[2:]); uid != 0 && !x.m.userContexts[uid] {
		return 3
	}
	status := x.control.Command(binary.BigEndian.Uint16(in), in, out)
	if status == deferLAG {
		x.peer.Poll(x.send)
	}
	return status
}
func (x *multiportSwitch) drainPeer() {
	for i := 0; i < 128; i++ {
		msg, ok := x.peers.TryReceive()
		if !ok {
			break
		}
		x.peer.Receive(string(msg.From), msg.Data)
		device.ReleasePacketConsume(msg.Data)
		if i == 127 {
			x.wake()
		}
	}
}

// Linux may switch the sibling root immediately after the primary command
// completes. Queue the new inventory before returning to the driver.
func (x *multiportSwitch) flushTargets() {
	if x.active() && x.dirty && x.publish() {
		x.peer.Poll(x.send)
	}
}

func (x *multiportSwitch) poll() error {
	if x.retry != nil {
		x.retry.Stop()
		x.retry = nil
	}
	connected := ""
	for _, p := range x.peers.List() {
		if p.ID == x.id && p.Connected {
			connected = string(p.ID)
		}
	}
	x.peer.Connect(connected)
	x.peer.SetEnabled(x.m.enabled && x.m.initialized && x.m.embedded)
	x.drainPeer()
	if x.receiveErr != nil {
		err := x.receiveErr
		x.receiveErr = nil
		return err
	}
	if x.peer.Enabled() && x.dirty && !x.publish() {
		return fmt.Errorf("cannot publish multiport wire target")
	}
	x.peer.Poll(x.send)
	c := x.pending
	if c == nil {
		return nil
	}
	x.pending = nil
	out := c.descriptor[32:48]
	clear(out)
	var status byte
	if !time.Now().Before(c.deadline) {
		if c.rootID == 0 {
			x.control.Reset()
		}
		status = 4
	} else if c.rootID != 0 {
		a, b := x.peer.Session()
		if !x.active() || c.generation != x.generation || c.session != [2]uint64{a, b} {
			status = 3
		} else {
			status = x.installRoot(c.rootID)
		}
	} else {
		status = x.command(c.descriptor[16:32], out)
	}
	if status == deferLAG {
		x.pending = c
		x.wake()
		return nil
	}
	out[0] = status
	return x.m.finishCommand(c.address, c.descriptor, 0, c.eqs)
}

// Only kernel FDB tables are eligible as the peer's root. Leases distinguish
// a deleted table from a subsequent allocation with the same firmware ID.
func (x *multiportSwitch) publish() bool {
	lease := x.generation
	if lease == 0 {
		lease = 1
	}
	targets := []mpesw.Target{{Deliver: true, ID: 0xffff, Lease: lease}}
	for _, id := range []uint16{0, 0xfffe} {
		if x.m.switchVportExists(id) {
			targets = append(targets, mpesw.Target{Deliver: true, ID: uint32(id), Lease: lease})
		}
	}
	for i, sf := range x.m.sfs {
		if sf.model != nil && x.sfLease[i] != 0 {
			targets = append(targets, mpesw.Target{Deliver: true, ID: uint32(SFBaseID + i), Lease: x.sfLease[i]})
		}
	}
	if x.secondary && x.active() && x.root != 0 {
		// Echo the exact primary table allocation used for secondary lookups.
		// Only the secondary can bind a remote root, so the reverse publication
		// serves as confirmation and cannot redirect a primary lookup.
		targets = append(targets, mpesw.Target{ID: x.root, Lease: x.rootLease})
	} else if !x.secondary {
		for id, t := range x.m.tables {
			if t.kind == 4 && t.owner == 0 && t.lease != 0 {
				targets = append(targets, mpesw.Target{ID: id, Lease: t.lease})
			}
		}
	}
	if !x.peer.SetTargets(targets) {
		return false
	}
	x.dirty = false
	return true
}

// LAG negotiation and SET_FLOW_TABLE_ROOT are separate commands. Only the
// primary can resolve a bucket jump once both PFs use this exact FDB.
func (x *multiportSwitch) ownsSharedRoot() bool {
	if !x.active() || x.secondary {
		return false
	}
	id := x.m.fdbRoot
	ft := x.m.tables[id]
	return ft != nil && ft.lease != 0 && x.peer.Target(false, id) == ft.lease
}

func (x *multiportSwitch) bindRoot(in []byte) byte {
	if len(in) != 64 || !x.secondary || !x.ownsPeer(binary.BigEndian.Uint16(in[30:])) || !allZero(in[2:16]) || in[16] != 4 || !allZero(in[17:21]) || !allZero(in[24:28]) || in[28] != 0x80 || in[29] != 0 || !allZero(in[32:]) {
		return 3
	}
	// Consume queued replacements even when the same table ID is cached.
	x.drainPeer()
	if !x.active() || x.receiveErr != nil {
		return 3
	}
	id := binary.BigEndian.Uint32(in[20:])
	if id == 0 {
		return 3
	}
	return x.installRoot(id)
}

func (x *multiportSwitch) installRoot(id uint32) byte {
	lease := x.peer.Target(false, id)
	if lease == 0 {
		return deferLAG
	}
	x.root, x.rootLease = id, lease
	x.dirty = true
	x.flushTargets()
	return 0
}

func (x *multiportSwitch) forwardRoot(packet *switchPacket, match [512]byte) error {
	p := mpesw.Packet{SourceOwner: x.plane(), SourceVport: packet.source, SourceSQN: packet.sqn, RegisterB: packet.registerB, FlowTag: packet.flowTag, Frame: packet.frame, Table: x.root, TargetLease: x.rootLease, Hops: 1, Budget: 64}
	copy(p.Metadata[:], match[208:240])
	if x.peer.Target(false, x.root) != x.rootLease || !x.peer.Send(p, x.send) {
		x.m.stats.Add(statistics.SwitchUnavailable, 1)
	}
	return nil
}

// Aggregate manager receive traffic on the primary without entering its FDB again.
func (x *multiportSwitch) aggregate(packet *switchPacket, match [512]byte, e *flowEvaluation) bool {
	p := mpesw.Packet{NIC: true, NICGeneration: x.nicToken, Deliver: true, Vport: 0xfffe, TargetLease: x.peer.Target(true, 0xfffe), SourceOwner: x.plane(), SourceVport: packet.source, Hops: 1, Frame: packet.frame, RegisterB: e.registerB, FlowTag: e.flowTag}
	copy(p.Metadata[:], match[208:240])
	return x.peer.Send(p, x.send)
}
