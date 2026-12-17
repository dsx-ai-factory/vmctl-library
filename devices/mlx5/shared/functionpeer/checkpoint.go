// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package functionpeer

import (
	"encoding/json"
	"fmt"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/checkpointjson"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/functioncontrol"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/mpesw"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/multiport"
)

type functionCheckpoint struct {
	Present       bool
	Admin         byte
	GUID          functioncontrol.VFGUIDPolicy
	MAC           [6]byte
	Local, Remote functioncontrol.VportSnapshot
}
type endpointCheckpoint struct {
	Coordinated           *mpesw.Checkpoint
	Wires                 [4]*multiport.Checkpoint
	Version               int
	ConnectX9, Manager    bool
	Plane                 uint8
	Total, Count          uint16
	Gate                  bool
	Admin                 byte
	Adaptive, Window      bool
	Local, Remote         functioncontrol.VportSnapshot
	LocalSet, RemoteValid bool
	Functions             [64]*functionCheckpoint
}

func (e *Endpoint) snapshotCheckpoint() (endpointCheckpoint, error) {
	s := endpointCheckpoint{Version: 2, ConnectX9: e.connectX9, Manager: e.manager, Plane: e.plane, Total: e.vfTotal, Count: e.vfCount, Gate: e.gate, Admin: e.admin, Adaptive: e.adaptiveRetry, Window: e.txWindow, Local: e.localVport, Remote: e.remoteVport, LocalSet: e.localVportSet, RemoteValid: e.vportValid}
	s.Local.Nonce, s.Remote.Nonce = 0, 0
	for i, f := range e.functions {
		if f != nil {
			s.Functions[i] = &functionCheckpoint{f.present, f.admin, f.guidPolicy, f.permanentMAC, f.local, f.remote}
			s.Functions[i].Local.Nonce, s.Functions[i].Remote.Nonce = 0, 0
		}
	}
	for i, w := range e.multiport {
		if w != nil {
			state, err := w.Snapshot()
			if err != nil {
				return endpointCheckpoint{}, err
			}
			s.Wires[i] = &state
		}
	}
	if e.coordinatedPeer != nil {
		state, err := e.coordinatedPeer.Snapshot()
		if err != nil {
			return endpointCheckpoint{}, err
		}
		s.Coordinated = &state
	}
	return s, nil
}
func (e *Endpoint) Serialize() (json.RawMessage, error) {
	if err := e.CheckpointReady(); err != nil {
		return nil, err
	}
	s, err := e.snapshotCheckpoint()
	if err != nil {
		return nil, err
	}
	return json.Marshal(s)
}
func (e *Endpoint) CheckpointReady() error {
	if e.introspection != nil {
		if err := e.introspection.CheckpointReady(); err != nil {
			return err
		}
	}
	for _, w := range e.multiport {
		if w != nil {
			if err := w.CheckpointReady(); err != nil {
				return err
			}
		}
	}
	if e.coordinatedPeer != nil {
		if err := e.coordinatedPeer.CheckpointReady(); err != nil {
			return err
		}
	}
	_, err := e.snapshotCheckpoint()
	return err
}
func (e *Endpoint) PrepareRestore(data json.RawMessage) (func(), error) {
	if err := e.CheckpointReady(); err != nil {
		return nil, err
	}
	return e.prepareCheckpointRestore(data)
}

// Resume may rebind an already validated checkpoint while sibling reconnect is pending.
func (e *Endpoint) prepareCheckpointRestore(data json.RawMessage) (func(), error) {
	var s endpointCheckpoint
	if err := checkpointjson.Decode(data, &s); err != nil {
		return nil, err
	}
	if s.Version != 2 || s.ConnectX9 != e.connectX9 || s.Manager != e.manager || s.Plane != e.plane || s.Total != e.vfTotal || s.Count > s.Total || s.Admin > 2 || s.Functions[0] != nil {
		return nil, fmt.Errorf("invalid function-peer checkpoint profile or inventory")
	}
	for i, f := range s.Functions {
		if f != nil && (i > int(s.Total) || f.Admin > 2) {
			return nil, fmt.Errorf("invalid function-peer checkpoint slot %d", i)
		}
	}
	var commits []func()
	for i, saved := range s.Wires {
		if (saved != nil) != (e.multiport[i] != nil) {
			return nil, fmt.Errorf("multiport checkpoint wiring differs at plane %d", i)
		}
		if saved != nil {
			commit, err := e.multiport[i].PrepareRestore(*saved)
			if err != nil {
				return nil, err
			}
			commits = append(commits, commit)
		}
	}
	if (s.Coordinated != nil) != (e.coordinatedPeer != nil) {
		return nil, fmt.Errorf("coordinated multiport checkpoint wiring differs")
	}
	if s.Coordinated != nil {
		commit, err := e.coordinatedPeer.PrepareRestore(*s.Coordinated)
		if err != nil {
			return nil, err
		}
		commits = append(commits, commit)
	}
	return func() {
		e.applyCheckpoint(s)
		for _, commit := range commits {
			commit()
		}
		e.beginCheckpointReconnect()
	}, nil
}
func (e *Endpoint) applyCheckpoint(s endpointCheckpoint) {
	e.gate, e.admin, e.adaptiveRetry, e.txWindow = s.Gate, s.Admin, s.Adaptive, s.Window
	e.vfCount = s.Count
	e.localVport, e.remoteVport = s.Local, s.Remote
	e.localVportSet, e.vportValid, e.vportDirty = s.LocalSet, s.RemoteValid, true
	for i, saved := range s.Functions {
		if saved == nil {
			continue
		}
		f := e.Function(uint16(i))
		f.admin, f.guidPolicy, f.permanentMAC = saved.Admin, saved.GUID, saved.MAC
		f.local, f.remote = saved.Local, saved.Remote
		// Host presence is reconstructed by the supported VF attachment lifecycle;
		// never pre-open a saved VF and prevent that lifecycle from creating it.
		if e.manager {
			f.present = saved.Present
		}
		f.dirty, f.policyDirty, f.macDirty, f.guidDirty = true, true, functioncontrol.ValidVFMAC(f.permanentMAC), f.guidPolicy.Valid()
		if f.macDirty && f.macRevision == 0 {
			f.macRevision = 1
		}
	}
}

// ResumeCheckpoint discards transport sessions, not guest policy. Fresh peer
// handshakes bind restored observations to new nonces before admitting packets.
func (e *Endpoint) ResumeCheckpoint() error {
	saved, err := e.snapshotCheckpoint()
	if err != nil {
		return err
	}
	data, err := json.Marshal(saved)
	if err != nil {
		return err
	}
	commit, err := e.prepareCheckpointRestore(data)
	if err != nil {
		return err
	}
	// The coordinated graph has already been restored. Reset ordinary
	// function channels without invoking the sibling's destructive reset hooks.
	coordinated := e.coordinatedPeer
	e.coordinatedPeer = nil
	e.Reset()
	e.coordinatedPeer = coordinated
	commit()
	e.connected = false
	e.peer = ""
	return nil
}

func (e *Endpoint) beginCheckpointReconnect() {
	if e.introspection != nil {
		e.introspection.Bind(0)
	}
	e.checkpointPending = e.manager
	e.checkpointPFWaiting = e.manager
	e.checkpointVFWaiting = 0
	if e.manager {
		for i, f := range e.functions {
			if f != nil && f.present {
				e.checkpointVFWaiting |= uint64(1) << i
			}
		}
	}
}
func (e *Endpoint) finishCheckpointReconnect() {
	if !e.checkpointPFWaiting && e.checkpointVFWaiting == 0 {
		e.checkpointPending = false
	}
}
