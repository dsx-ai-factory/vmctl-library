// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import "fmt"

type nativePeerCheckpoint struct {
	Owner                       uint16
	Epoch, RootEpoch, RootToken uint64
	Root                        uint32
}

func (m *Model) nativePeerCheckpoint() []nativePeerCheckpoint {
	var peers []nativePeerCheckpoint
	for _, p := range m.multiportPeers() {
		s := nativePeerCheckpoint{Owner: p.multiportOwner, Epoch: p.multiportEpoch, Root: p.peerRoot, RootEpoch: p.peerRootEpoch, RootToken: p.peerRootToken}
		if !m.peerRootPinnedFrom(p, p.peerRoot) {
			s.Root, s.RootEpoch, s.RootToken = 0, 0, 0
		}
		peers = append(peers, s)
	}
	return peers
}
func (m *Model) prepareNativePeers(restored *Model, active bool, saved []nativePeerCheckpoint) (func(), error) {
	configured := m.multiportPeers()
	if len(saved) != len(configured) || active && len(saved) != int(m.multiportPortCount())-1 {
		return nil, fmt.Errorf("checkpoint multiport sibling layout differs")
	}
	seen := map[uint16]bool{}
	for _, s := range saved {
		p := m.multiportPeerFor(s.Owner)
		if p == nil || seen[s.Owner] || active && s.Epoch == 0 {
			return nil, fmt.Errorf("invalid checkpoint multiport sibling %d", s.Owner)
		}
		seen[s.Owner] = true
		if s.Root != 0 {
			table := restored.tables[s.Root]
			if table == nil || table.kind != 4 || table.owner != 0 || s.RootToken == 0 || s.RootEpoch == 0 {
				return nil, fmt.Errorf("invalid checkpoint shared FDB root %d for sibling %d", s.Root, s.Owner)
			}
		}
	}
	if restored.remoteRoot != 0 && (!seen[restored.remoteRootOwner] || restored.remoteRootToken == 0 || restored.remoteRootEpoch == 0) {
		return nil, fmt.Errorf("invalid checkpoint remote FDB root")
	}
	return func() {
		m.multiportState.RestoreCheckpoint(active)
		for _, s := range saved {
			p := m.multiportPeerFor(s.Owner)
			p.multiportEpoch, p.peerRoot, p.peerRootEpoch, p.peerRootToken = s.Epoch, s.Root, s.RootEpoch, s.RootToken
		}
	}, nil
}
