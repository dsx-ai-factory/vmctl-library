// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package mpesw

import (
	"cmp"
	"encoding/binary"
	"slices"
)

// Target describes a receiver-owned switch resource without exposing its memory.
type Target struct {
	Deliver bool
	ID      uint32
	Lease   uint64
}
type targetKey struct {
	deliver bool
	id      uint32
}

const maxTargets = 600

var _ [MaxMessageSize - peerHeader - 16*maxTargets]byte

// SetTargets copies the owner's current inventory. Publication is atomic at the
// receiver and retried under queue pressure. Enumeration order is immaterial.
func (p *Peer) SetTargets(targets []Target) bool {
	if len(targets) > maxTargets {
		return false
	}
	next := slices.Clone(targets)
	slices.SortFunc(next, func(a, b Target) int {
		if a.Deliver != b.Deliver {
			if a.Deliver {
				return 1
			}
			return -1
		}
		return cmp.Compare(a.ID, b.ID)
	})
	for i, t := range next {
		if t.Lease == 0 || t.ID > 0xffffff || t.Deliver && t.ID > 0xffff || !t.Deliver && t.ID == 0 || i > 0 && t.Deliver == next[i-1].Deliver && t.ID == next[i-1].ID {
			return false
		}
	}
	if !slices.Equal(next, p.targets) {
		p.targets = next
		p.targetsDirty = true
	}
	return true
}
func (p *Peer) Target(deliver bool, id uint32) uint64 {
	if !p.Enabled() {
		return 0
	}
	return p.remoteTargets[targetKey{deliver, id}]
}
func (p *Peer) pollTargets(send func(string, []byte) bool) {
	if !p.Ready() || !p.targetsDirty {
		return
	}
	b := append(p.header(3), make([]byte, 16*len(p.targets))...)
	for i, t := range p.targets {
		record := b[peerHeader+16*i : peerHeader+16*(i+1)]
		if t.Deliver {
			record[0] = 1
		}
		binary.BigEndian.PutUint32(record[4:], t.ID)
		binary.BigEndian.PutUint64(record[8:], t.Lease)
	}
	if send(p.peer, b) {
		p.targetsDirty = false
	}
}
func (p *Peer) receiveTargets(wire []byte) {
	if !p.Ready() || wire[9] != 0 || binary.BigEndian.Uint64(wire[16:]) != p.remoteEpoch || binary.BigEndian.Uint64(wire[24:]) != p.epoch || (len(wire)-peerHeader)%16 != 0 || (len(wire)-peerHeader)/16 > maxTargets {
		return
	}
	next := make(map[targetKey]uint64)
	for i := peerHeader; i < len(wire); i += 16 {
		b := wire[i : i+16]
		key := targetKey{b[0] != 0, binary.BigEndian.Uint32(b[4:])}
		lease := binary.BigEndian.Uint64(b[8:])
		if b[0] > 1 || !zero(b[1:4]) || lease == 0 || key.id > 0xffffff || key.deliver && key.id > 0xffff || !key.deliver && key.id == 0 || next[key] != 0 {
			return
		}
		next[key] = lease
	}
	p.remoteTargets = next
}

// TargetsPending reports whether a changed owner inventory still needs publication.
func (p *Peer) TargetsPending() bool { return p.targetsDirty }
