// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package multiport

import (
	"encoding/binary"
	"fmt"
	"math"
)

// Checkpoint preserves logical root leases. Local/Remote are handoff evidence,
// never reused as live transport nonces. Both restored endpoints must prove
// the captured pairing and complete a handshake with fresh nonces.
type Checkpoint struct {
	Version                             int
	Peer                                string
	Generation, Local, Remote           uint64
	Ready                               bool
	RootSequence, RootAck, RootReceived uint64
	RootReceivedTable                   uint32
	RootStatus                          byte
}

func (w *Wire) Snapshot() (Checkpoint, error) {
	if w.rootPending != nil {
		return Checkpoint{}, fmt.Errorf("multiport checkpoint requires completed root operations")
	}
	if w.restoreCheckpoint != nil {
		return *w.restoreCheckpoint, nil
	}
	return Checkpoint{1, w.peer, w.generation, w.local, w.remote, w.ready, w.rootSequence, w.rootAck, w.rootReceived, w.rootReceivedTable, w.rootStatus}, nil
}
func (w *Wire) PrepareRestore(s Checkpoint) (func(), error) {
	if s.Version != 1 || s.Generation == 0 || s.Generation == math.MaxUint64 || s.Local == 0 || len(s.Peer) > 1024 || s.RootReceivedTable > 0xffffff || s.Ready && (s.Peer == "" || s.Remote == 0) {
		return nil, fmt.Errorf("invalid multiport wire checkpoint")
	}
	return func() {
		w.Reset() // Keep/mint this process's fresh nonce, never the saved nonce.
		w.peer = ""
		w.rootSequence, w.rootAck, w.rootReceived = s.RootSequence, s.RootAck, s.RootReceived
		w.rootReceivedTable, w.rootStatus = s.RootReceivedTable, s.RootStatus
		if s.Ready {
			copy := s
			w.restoreCheckpoint = &copy
			w.generation = s.Generation
		} else {
			w.generation = s.Generation + 1
		}
	}, nil
}
func (w *Wire) receiveCheckpoint(from string, p []byte) {
	s := w.restoreCheckpoint
	if s == nil || len(p) != wireHeader+16 || from != s.Peer || binary.BigEndian.Uint64(p[wireHeader:]) != s.Remote || binary.BigEndian.Uint64(p[wireHeader+8:]) != s.Local {
		return
	}
	remote := binary.BigEndian.Uint64(p[16:])
	if w.remote != remote {
		w.remote = remote
		w.ready = false
		w.hello = true
	}
	w.ack = true
}

// RestoreCheckpoint is called only by the frozen owner after validating its
// configured sibling backend and serialized forwarding graph.
func (s *State) RestoreCheckpoint(active bool) { s.active = active }

// CheckpointReady prevents a second capture while restored transport is unproven.
func (p *Wire) CheckpointReady() error {
	if p.restoreCheckpoint != nil {
		return fmt.Errorf("multiport checkpoint requires a completed reconnect")
	}
	_, err := p.Snapshot()
	return err
}
