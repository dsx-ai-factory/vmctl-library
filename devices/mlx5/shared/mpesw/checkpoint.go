// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package mpesw

import (
	"encoding/binary"
	"fmt"
	"slices"
)

// Checkpoint separates the logical forwarding lease from live transport epochs.
// Saved transport epochs are pairing evidence, never restored as live nonces.
type Checkpoint struct {
	Version                       int
	Peer                          string
	Local, Remote                 uint64
	Logical                       [2]uint64
	Enabled, RemoteEnabled, Ready bool
	Targets, RemoteTargets        []Target
	Mode, VportMode               *ModeCheckpoint
}
type ModeCheckpoint struct {
	Master                    bool
	Kind                      byte
	Session                   [2]uint64
	Token                     uint64
	Active, Native, Done      bool
	Status                    byte
	RemoteToken               uint64
	RemoteFlags, RemoteStatus byte
}

func snapshotMode(m *Mode) (*ModeCheckpoint, error) {
	if m == nil {
		return nil, nil
	}
	if m.waiting || m.ackDirty {
		return nil, fmt.Errorf("multiport checkpoint requires completed mode transitions")
	}
	return &ModeCheckpoint{m.master, m.kind, m.session, m.token, m.active, m.native, m.done, m.status, m.remoteToken, m.remoteFlags, m.remoteStatus}, nil
}
func (p *Peer) Snapshot() (Checkpoint, error) {
	if p.restoreCheckpoint != nil {
		return *p.restoreCheckpoint, nil
	}
	mode, err := snapshotMode(p.mode)
	if err != nil {
		return Checkpoint{}, err
	}
	vport, err := snapshotMode(p.vportMode)
	if err != nil {
		return Checkpoint{}, err
	}
	a, b := p.Session()
	s := Checkpoint{Version: 1, Peer: p.peer, Local: p.epoch, Remote: p.remoteEpoch, Logical: [2]uint64{a, b}, Enabled: p.enabled, RemoteEnabled: p.remoteEnabled, Ready: p.Ready(), Targets: slices.Clone(p.targets), Mode: mode, VportMode: vport}
	for k, v := range p.remoteTargets {
		s.RemoteTargets = append(s.RemoteTargets, Target{k.deliver, k.id, v})
	}
	if (mode != nil && mode.Active || vport != nil && vport.Active) && !p.Enabled() {
		return Checkpoint{}, fmt.Errorf("multiport checkpoint requires connected siblings")
	}
	return s, nil
}
func validateMode(m *Mode, s *ModeCheckpoint) bool {
	return (m == nil) == (s == nil) && (s == nil || m.master == s.Master && m.kind == s.Kind && s.RemoteFlags <= 3 && s.RemoteFlags != 2 && (!s.Native || s.Active))
}
func restoreMode(m *Mode, s *ModeCheckpoint) {
	if s == nil {
		return
	}
	m.session, m.token, m.active, m.native, m.done, m.status = s.Session, s.Token, s.Active, s.Native, s.Done, s.Status
	m.remoteToken, m.remoteFlags, m.remoteStatus = s.RemoteToken, s.RemoteFlags, s.RemoteStatus
	m.waiting, m.ackDirty = false, false
}
func (p *Peer) PrepareRestore(s Checkpoint) (func(), error) {
	if s.Version != 1 || s.Local == 0 || len(s.Peer) > 1024 || s.Ready && (s.Peer == "" || s.Remote == 0) || !validateMode(p.mode, s.Mode) || !validateMode(p.vportMode, s.VportMode) {
		return nil, fmt.Errorf("invalid coordinated multiport checkpoint")
	}
	probe := &Peer{}
	if !probe.SetTargets(s.Targets) || !probe.SetTargets(s.RemoteTargets) {
		return nil, fmt.Errorf("invalid checkpoint multiport targets")
	}
	if s.Enabled && s.RemoteEnabled && s.Ready && (s.Logical[0] == 0 || s.Logical[1] == 0) {
		return nil, fmt.Errorf("invalid checkpoint multiport lease")
	}
	return func() {
		// Reset transport without firing mode-revocation callbacks into the
		// already restored forwarding graph. Normal resets still revoke it.
		if p.epoch != 0 {
			p.epoch++
		}
		p.recoveryEpoch, p.remoteEpoch = 0, 0
		p.restoreCheckpoint = nil
		p.logical = [2]uint64{}
		p.acknowledged, p.dirty, p.targetsDirty = false, true, true
		p.peer = ""
		p.enabled, p.remoteEnabled = s.Enabled, s.RemoteEnabled
		p.targets = slices.Clone(s.Targets)
		p.remoteTargets = make(map[targetKey]uint64)
		for _, t := range s.RemoteTargets {
			p.remoteTargets[targetKey{t.Deliver, t.ID}] = t.Lease
		}
		if s.Ready {
			copy := s
			p.restoreCheckpoint = &copy
			p.logical = s.Logical
		}
		restoreMode(p.mode, s.Mode)
		restoreMode(p.vportMode, s.VportMode)
	}, nil
}
func (p *Peer) receiveCheckpoint(from string, wire []byte) {
	s := p.restoreCheckpoint
	if s == nil || len(wire) != peerHeader+16 || from != s.Peer || wire[9] > 1 || binary.BigEndian.Uint64(wire[32:]) != s.Remote || binary.BigEndian.Uint64(wire[40:]) != s.Local {
		return
	}
	epoch, echo := binary.BigEndian.Uint64(wire[16:]), binary.BigEndian.Uint64(wire[24:])
	if wire[8] == 9 && (p.remoteEpoch != 0 && epoch != p.remoteEpoch || echo != p.epoch) {
		return
	}
	p.remoteEpoch = epoch
	p.remoteEnabled = wire[9] != 0
	p.dirty = true
	if wire[8] == 9 {
		p.acknowledged = true
		p.restoreCheckpoint = nil
	}
}

// ControllerCheckpoint contains guest-visible command state, without its backend.
type ControllerCheckpoint struct{ Active, Native, Vport bool }

func (c *Controller) Snapshot() ControllerCheckpoint {
	return ControllerCheckpoint{c.active, c.nativeFDB, c.vportActive}
}
func (c *Controller) RestoreCheckpoint(s ControllerCheckpoint) {
	c.active, c.nativeFDB, c.vportActive = s.Active, s.Native, s.Vport
}

// CheckpointReady prevents a second capture while restored transport is unproven.
func (p *Peer) CheckpointReady() error {
	if p.restoreCheckpoint != nil {
		return fmt.Errorf("multiport checkpoint requires a completed reconnect")
	}
	_, err := p.Snapshot()
	return err
}

// CheckpointReady rejects replacement of a live controller's forwarding state.
func (c *Controller) CheckpointReady() error {
	if c != nil && (c.active || c.nativeFDB || c.vportActive) {
		return fmt.Errorf("checkpoint does not support active multiport configurations")
	}
	return nil
}
