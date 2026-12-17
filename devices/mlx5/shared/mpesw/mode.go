// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package mpesw

import (
	"encoding/binary"
	"fmt"
	"math"
)

// Mode runs a single LAG transition over the sibling channel. All callbacks
// execute on this owner's event thread. Activate must preserve inactive state
// on failure; revoke must unconditionally discard local forwarding authority.
// The channel's admission is distinct from LAG mode and must already be open.
// A firmware adapter must retain command ownership until Result reports done.
type Mode struct {
	activateToken             func(uint64) byte
	peer                      *Peer
	kind                      byte
	master                    bool
	activate                  func(bool) byte
	revoke                    func()
	session                   [2]uint64
	token                     uint64
	active, native            bool
	waiting, done             bool
	status                    byte
	remoteToken               uint64
	remoteFlags, remoteStatus byte
	ackDirty                  bool
}

// ConfigureMode installs a single owner-local lifecycle before use. Only the
// trusted PF0 adapter may select master; PF1 handles requests from that sibling.
func (p *Peer) ConfigureMode(master bool, activate func(bool) byte, revoke func()) (*Mode, error) {
	if p.mode != nil || activate == nil || revoke == nil {
		return nil, fmt.Errorf("invalid or duplicate multiport mode configuration")
	}
	m := &Mode{kind: 4, peer: p, master: master, activate: activate, revoke: revoke}
	p.mode = m
	return m, nil
}

func (m *Mode) sync() {
	a, b := m.peer.Session()
	next := [2]uint64{a, b}
	if next == m.session {
		return
	}
	m.revoke()
	m.active, m.native = false, false
	// Even an ACK already received cannot complete a firmware command after
	// its session was revoked but before the owner consumed the result.
	if m.master && (m.waiting || m.done) {
		m.waiting, m.done, m.status = false, true, 4
	}
	m.remoteToken, m.remoteFlags, m.remoteStatus, m.ackDirty = 0, 0, 0, false
	m.session = next
}

// Begin starts one transition. Completion requires an acknowledgment carrying
// both current channel epochs and this request's monotonic token. A failed
// activation leaves both owners inactive. Disable revokes the local owner
// immediately and waits for the sibling's revocation before reporting success.
func (m *Mode) Begin(enabled, native bool) bool {
	m.sync()
	if !m.master || m.waiting || m.session[0] == 0 || m.session[1] == 0 || m.token == math.MaxUint64 || !enabled && native || enabled && m.active {
		return false
	}
	m.token++
	m.done, m.status = false, 0
	if enabled {
		if status := m.applyActivate(native, m.token); status != 0 {
			m.done, m.status = true, status
			return true
		}
	} else {
		m.revoke()
	}
	m.active, m.native, m.waiting = enabled, native, true
	return true
}

// Result synchronizes session revocation before exposing completion. Callers
// must not translate an unfinished result into a firmware success or error.
func (m *Mode) Result() (done bool, status byte) {
	m.sync()
	return m.done, m.status
}

// Active excludes an activation still waiting for the sibling's acknowledgment.
func (m *Mode) Active() bool { m.sync(); return m.active && !m.waiting }

// Cancel revokes the whole channel, invalidating a queued request or response.
// Reopening transport requires a fresh handshake and an explicit new Begin.
func (m *Mode) Cancel() { m.peer.Reset() }

func (m *Mode) flags() byte {
	var flags byte
	if m.active {
		flags = 1
	}
	if m.native {
		flags |= 2
	}
	return flags
}
func (m *Mode) poll(send func(string, []byte) bool) {
	m.sync()
	if m.session[0] == 0 || m.session[1] == 0 {
		return
	}
	kind, token, flags, status := m.kind, m.token, m.flags(), byte(0)
	if m.master {
		if !m.waiting {
			return
		}
	} else {
		if !m.ackDirty {
			return
		}
		kind, token, flags, status = m.kind+1, m.remoteToken, m.remoteFlags, m.remoteStatus
	}
	wire := append(m.peer.header(kind), make([]byte, 16)...)
	binary.BigEndian.PutUint64(wire[32:], token)
	wire[40], wire[41] = flags, status
	if send(m.peer.peer, wire) && !m.master {
		m.ackDirty = false
	}
}
func (m *Mode) receive(wire []byte) {
	m.sync()
	if len(wire) != peerHeader+16 || wire[9] != 0 || m.session[0] == 0 || m.session[1] == 0 || binary.BigEndian.Uint64(wire[16:]) != m.peer.remoteEpoch || binary.BigEndian.Uint64(wire[24:]) != m.peer.epoch || !zero(wire[42:]) {
		return
	}
	token, flags, status := binary.BigEndian.Uint64(wire[32:]), wire[40], wire[41]
	if token == 0 || flags > 3 || flags == 2 {
		return
	}
	if m.master {
		if wire[8] != m.kind+1 || !m.waiting || token != m.token || flags != m.flags() {
			return
		}
		if status != 0 {
			m.revoke()
			m.active, m.native = false, false
		}
		m.waiting, m.done, m.status = false, true, status
		return
	}
	if wire[8] != m.kind || status != 0 || token < m.remoteToken {
		return
	}
	if token == m.remoteToken {
		if flags == m.remoteFlags {
			m.ackDirty = true
		}
		return
	}
	enabled, native := flags&1 != 0, flags&2 != 0
	if enabled {
		if m.active {
			// A new activation requires teardown, even with the same parameters.
			status = 6
		} else {
			status = m.applyActivate(native, token)
		}
	} else {
		m.revoke()
	}
	if status == 0 {
		m.active, m.native = enabled, native
	}
	m.remoteToken, m.remoteFlags, m.remoteStatus, m.ackDirty = token, flags, status, true
}

// ConfigureVportMode binds the separate NIC aggregation lifecycle. It shares
// transport generations with LAG but has independent request tokens and ACKs.
func (p *Peer) ConfigureVportMode(master bool, activate func(uint64) byte, revoke func()) (*Mode, error) {
	if p.mode == nil || p.vportMode != nil || activate == nil || revoke == nil {
		return nil, fmt.Errorf("incomplete or duplicate vport mode configuration")
	}
	m := &Mode{kind: 6, peer: p, master: master, activateToken: activate, revoke: revoke}
	p.vportMode = m
	return m, nil
}

func (m *Mode) applyActivate(native bool, token uint64) byte {
	if m.activateToken != nil {
		return m.activateToken(token)
	}
	return m.activate(native)
}
