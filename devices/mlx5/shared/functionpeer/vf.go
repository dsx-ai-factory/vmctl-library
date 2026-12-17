// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package functionpeer

import (
	"fmt"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/functioncontrol"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/peerpacket"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/statistics"
	"github.com/NVIDIA/vmctl/pkg/device"
)

// Function is one generation-bound VF channel within the authorized PF peer.
// It owns packet buffers and observations, never the VF's guest DMA.
type Function struct {
	stats                       *statistics.Counters
	endpoint                    *Endpoint
	number                      uint16
	generation                  uint64
	present, dirty, policyDirty bool
	admin                       byte
	guidPolicy                  functioncontrol.VFGUIDPolicy
	guidDirty                   bool
	permanentMAC                [6]byte
	macRevision                 uint64
	macDirty                    bool
	local, remote               functioncontrol.VportSnapshot
	notifier                    device.Notifier
	receiveReady                func() bool
	packets                     [packetDepth][]byte
	head, count                 int
	wire                        []byte
}

func (e *Endpoint) SetVFCapacity(total uint16) error {
	if e.connectX9 || total > 63 {
		return fmt.Errorf("BF4 VF transport capacity exceeds 63: %d", total)
	}
	e.vfTotal = total
	return nil
}
func (e *Endpoint) SetVFCount(count uint16) {
	if e.manager || count > e.vfTotal || count == e.vfCount {
		return
	}
	e.vfCount = count
	for _, f := range e.functions {
		if f != nil {
			f.dirty = true
		}
	}
	e.notify()
}
func (e *Endpoint) VFInventory() (uint16, uint16) {
	if !e.manager || !e.connected && !e.checkpointPending {
		return e.vfTotal, 0
	}
	return e.vfTotal, e.vfCount
}
func (e *Endpoint) Function(number uint16) *Function {
	if number == 0 || number > e.vfTotal {
		return nil
	}
	if e.functions[number] == nil {
		e.functions[number] = &Function{endpoint: e, number: number, admin: 2}
		e.functions[number].setStatistics()
	}
	return e.functions[number]
}
func (e *Endpoint) nextVFGeneration() uint64 {
	if e.vfGeneration == 0 {
		e.vfGeneration = e.nonce
	}
	e.vfGeneration++
	if e.vfGeneration == 0 {
		e.vfGeneration++
	}
	return e.vfGeneration
}
func (e *Endpoint) OpenFunction(number uint16) (*Function, error) {
	if e.manager || number == 0 || number > e.vfTotal {
		return nil, fmt.Errorf("invalid BF4 host VF channel %d", number)
	}
	if old := e.functions[number]; old != nil && old.present {
		return nil, fmt.Errorf("BF4 VF channel %d already attached", number)
	}
	f := &Function{endpoint: e, number: number, generation: e.nextVFGeneration(), present: true, dirty: true, admin: 2}
	f.setStatistics()
	if old := e.functions[number]; old != nil {
		f.permanentMAC, f.macRevision = old.permanentMAC, old.macRevision
		f.guidPolicy = old.guidPolicy
		f.admin, f.local = old.admin, old.local
	}
	e.functions[number] = f
	e.notify()
	return f, nil
}
func (f *Function) Close() {
	if !f.present {
		return
	}
	f.Discard()
	f.present = false
	f.notifier = nil
	f.generation = f.endpoint.nextVFGeneration()
	f.dirty = true
	f.endpoint.notify()
}
func (f *Function) SetNotifier(n device.Notifier)     { f.notifier = n }
func (f *Function) SetReceiveReady(ready func() bool) { f.receiveReady = ready }
func (f *Function) SetLocalVport(v functioncontrol.VportSnapshot) {
	if f.endpoint.manager || !f.present {
		return
	}
	v.Nonce = 0
	if f.local != v {
		f.local = v
		f.dirty = true
		f.endpoint.notify()
	}
}
func (f *Function) RemoteVport() (functioncontrol.VportSnapshot, bool) {
	return f.remote, f.endpoint.manager && (f.endpoint.connected || f.endpoint.checkpointPending) && f.present
}

// SetMAC stores desired slot policy on the manager; it is not an observation.
func (f *Function) SetMAC(mac [6]byte) error {
	if !f.endpoint.manager || !functioncontrol.ValidVFMAC(mac) {
		return fmt.Errorf("BF4 VF MAC policy requires manager authority and a unicast address")
	}
	if f.permanentMAC == mac {
		return nil
	}
	if f.macRevision == ^uint64(0) {
		return fmt.Errorf("BF4 VF MAC revision exhausted for function %d", f.number)
	}
	f.permanentMAC = mac
	f.macRevision++
	f.macDirty = true
	f.endpoint.notify()
	return nil
}
func (f *Function) SetGUIDPolicy(p functioncontrol.VFGUIDPolicy) error {
	if !f.endpoint.manager || !p.Valid() {
		return fmt.Errorf("BF4 GUID policy requires manager authority and valid fields")
	}
	if f.guidPolicy.Fields == p.Fields && f.guidPolicy.Node == p.Node && f.guidPolicy.Port == p.Port {
		return nil
	}
	if f.guidPolicy.Revision == ^uint64(0) {
		return fmt.Errorf("BF4 GUID revision exhausted")
	}
	p.Function = f.number
	p.Nonce = 0
	p.Revision = f.guidPolicy.Revision + 1
	f.guidPolicy = p
	f.guidDirty = true
	f.endpoint.notify()
	return nil
}
func (f *Function) DesiredGUID() functioncontrol.VFGUIDPolicy { return f.guidPolicy }
func (f *Function) DesiredMAC() [6]byte                       { return f.permanentMAC }
func (f *Function) Admin() byte                               { return f.admin }
func (f *Function) SetAdmin(admin byte) {
	if !f.endpoint.manager || admin > 2 || f.admin == admin {
		return
	}
	f.admin = admin
	f.policyDirty = true
	f.endpoint.notify()
	if admin == 0 {
		f.Discard()
	}
}
func (f *Function) Enabled() bool {
	return f.present && f.generation != 0 && f.endpoint.packetEnabled() && f.admin != 0 && f.endpoint.functions[f.number] == f
}
func (f *Function) packetReady() bool {
	return f.Enabled() && (f.receiveReady == nil || f.receiveReady())
}
func (f *Function) Discard() {
	f.stats.Add(statistics.DiscardDrops, uint64(f.count))
	f.stats.Queue(0)
	for f.count > 0 {
		device.ReleasePacketConsume(f.packets[f.head])
		f.packets[f.head] = nil
		f.head = (f.head + 1) % packetDepth
		f.count--
	}
}
func (f *Function) TryReceive() ([]byte, bool) {
	if !f.packetReady() {
		f.Discard()
		return nil, false
	}
	if f.count == 0 {
		return nil, false
	}
	b := f.packets[f.head]
	f.packets[f.head] = nil
	f.head = (f.head + 1) % packetDepth
	f.count--
	f.stats.Add(statistics.QueueDelivered, 1)
	f.stats.Queue(uint64(f.count))
	return b, true
}
func (f *Function) TryTransmit(frame []byte) bool {
	return f.TransmitResult(frame) == device.SendQueued
}
func (f *Function) TransmitResult(frame []byte) (result device.SendResult) {
	defer func() { observeSend(f.stats, result) }()
	if !f.Enabled() {
		return device.SendDisconnected
	}
	if f.dirty || f.policyDirty || f.endpoint.pending != nil {
		f.endpoint.notify()
		return device.SendFull
	}
	f.wire = peerpacket.EncodeEpochInto(f.wire, f.number, f.generation, frame)
	if f.wire == nil {
		return device.SendInvalid
	}
	return f.endpoint.peers.TrySend(f.endpoint.peer, f.wire)
}
func (e *Endpoint) resetVFChannels() {
	e.vfCountEpoch = 0
	if e.manager && !e.checkpointPending {
		e.vfCount = 0
	}
	for _, f := range e.functions {
		if f == nil {
			continue
		}
		f.Discard()
		if e.manager {
			f.macDirty = functioncontrol.ValidVFMAC(f.permanentMAC)
			f.guidDirty = f.guidPolicy.Valid()
		} else {
			f.permanentMAC = [6]byte{}
			f.guidPolicy = functioncontrol.VFGUIDPolicy{}
			f.guidDirty = false
			f.macRevision = 0
		}
		if e.manager {
			if !e.checkpointPending {
				f.present = false
			}
			f.generation = 0
			if !e.checkpointPending {
				f.remote = functioncontrol.VportSnapshot{}
			}
		} else {
			f.generation = e.nextVFGeneration()
			f.dirty = true
		}
	}
}

// receiveVF is called only after PF peer identity/connectivity has been checked.
func (e *Endpoint) receiveVF(data []byte) bool {
	if fn, gen, frame, ok := peerpacket.DecodeEpoch(data); ok {
		f := e.Function(fn)
		if f == nil || f.generation != gen || !f.packetReady() || f.count == packetDepth {
			switch {
			case f == nil:
				e.stats.Add(statistics.RXUnroutedDrops, 1)
			case f.generation != gen:
				f.stats.Add(statistics.RXStaleGenerationDrops, 1)
			case !f.packetReady():
				f.stats.Add(statistics.RXLinkDownDrops, 1)
			default:
				f.stats.Add(statistics.QueueFullDrops, 1)
			}
			device.ReleasePacketConsume(data)
			return true
		}
		copy(data, frame)
		f.packets[(f.head+f.count)%packetDepth] = data[:len(frame)]
		f.count++
		f.stats.Add(statistics.QueueAccepted, 1)
		f.stats.Queue(uint64(f.count))
		if f.notifier != nil {
			f.notifier.Notify()
		}
		return true
	}
	if policy, ok := functioncontrol.DecodeVFGUIDPolicy(data); ok {
		defer device.ReleasePacketConsume(data)
		if e.manager || policy.Nonce != e.nonce {
			return true
		}
		f := e.Function(policy.Function)
		if f == nil || policy.Revision <= f.guidPolicy.Revision {
			return true
		}
		f.guidPolicy = policy
		if f.notifier != nil {
			f.notifier.Notify()
		}
		return true
	}
	if policy, ok := functioncontrol.DecodeVFMACPolicy(data); ok {
		defer device.ReleasePacketConsume(data)
		if e.manager || policy.Nonce != e.nonce {
			return true
		}
		f := e.Function(policy.Function)
		if f == nil || policy.Revision <= f.macRevision {
			return true
		}
		f.permanentMAC, f.macRevision = policy.MAC, policy.Revision
		if f.notifier != nil {
			f.notifier.Notify()
		}
		return true
	}
	if state, ok := functioncontrol.DecodeVFState(data); ok {
		defer device.ReleasePacketConsume(data)
		if !e.manager || state.Total != e.vfTotal || state.Vport.Nonce != e.request {
			return true
		}
		f := e.Function(state.Function)
		if f == nil || state.Generation < f.generation {
			return true
		}
		if state.Generation != f.generation {
			f.Discard()
			if !e.checkpointPending {
				f.admin = 2
			}
			f.policyDirty = true
		}
		f.generation, f.present, f.remote = state.Generation, state.Present, state.Vport
		e.checkpointVFWaiting &^= uint64(1) << state.Function
		e.finishCheckpointReconnect()
		if !f.present {
			f.Discard()
		}
		if state.Generation >= e.vfCountEpoch {
			e.vfCountEpoch = state.Generation
			e.vfCount = state.Count
		}
		return true
	}
	if policy, ok := functioncontrol.DecodeVFPolicy(data); ok {
		defer device.ReleasePacketConsume(data)
		if e.manager || policy.Nonce != e.nonce {
			return true
		}
		f := e.Function(policy.Function)
		if f == nil || !f.present || f.generation != policy.Generation {
			return true
		}
		f.admin = policy.Admin
		if f.admin == 0 {
			f.Discard()
		}
		if f.notifier != nil {
			f.notifier.Notify()
		}
		return true
	}
	return false
}
func (e *Endpoint) flushVFChannels() error {
	if !e.connected || e.pending != nil {
		return nil
	}
	for _, f := range e.functions {
		if f == nil {
			continue
		}
		var wire []byte
		if e.manager && f.guidDirty && e.request != 0 {
			p := f.guidPolicy
			p.Nonce = e.request
			b := p.Encode()
			switch e.peers.TrySend(e.peer, b[:]) {
			case device.SendQueued:
				f.guidDirty = false
			case device.SendFull, device.SendDisconnected:
				return nil
			default:
				return fmt.Errorf("BF4 VF GUID transport rejected function %d", f.number)
			}
		}
		if e.manager && f.macDirty && e.request != 0 {
			b := functioncontrol.VFMACPolicy{Function: f.number, MAC: f.permanentMAC, Nonce: e.request, Revision: f.macRevision}.Encode()
			switch e.peers.TrySend(e.peer, b[:]) {
			case device.SendQueued:
				f.macDirty = false
			case device.SendFull, device.SendDisconnected:
				return nil
			default:
				return fmt.Errorf("BF4 VF MAC transport rejected function %d", f.number)
			}
		}
		if e.manager {
			if !f.policyDirty || f.generation == 0 || e.request == 0 {
				continue
			}
			b := functioncontrol.VFPolicy{Function: f.number, Admin: f.admin, Nonce: e.request, Generation: f.generation}.Encode()
			wire = b[:]
		} else {
			if !f.dirty {
				continue
			}
			v := f.local
			if !f.present || f.number > e.vfCount {
				v = functioncontrol.VportSnapshot{}
			}
			v.Nonce = e.nonce
			b := functioncontrol.VFState{Function: f.number, Total: e.vfTotal, Count: e.vfCount, Generation: f.generation, Present: f.present && f.number <= e.vfCount, Vport: v}.Encode()
			wire = b[:]
		}
		switch e.peers.TrySend(e.peer, wire) {
		case device.SendQueued:
			f.dirty = false
			f.policyDirty = false
		case device.SendFull:
			return nil
		case device.SendDisconnected:
			f.Discard()
			return nil
		default:
			return fmt.Errorf("BF4 VF control transport rejected function %d", f.number)
		}
	}
	return nil
}

func (e *Endpoint) discardVFPackets() {
	for _, f := range e.functions {
		if f != nil {
			f.Discard()
		}
	}
}
