// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: Apache-2.0

// Package functioncontrol defines the bounded host-enable and policy exchange between
// separately scheduled PCI functions. It owns no DMA and trusts no peer identity:
// the caller must authenticate the sender using runtime membership first.
package functioncontrol

import "encoding/binary"

const (
	Hello   byte = 1
	Request byte = 2
	State   byte = 3
	Size         = 26
)

type Message struct {
	Kind    byte
	Nonce   uint64
	Enabled bool
	Admin   byte // 0=down, 1=up, 2=auto; only meaningful for State.
}

func (m Message) Encode() [Size]byte {
	var b [Size]byte
	copy(b[:8], "MLX5EC02")
	b[8] = m.Kind
	binary.BigEndian.PutUint64(b[16:24], m.Nonce)
	if m.Enabled {
		b[24] = 1
	}
	b[25] = m.Admin
	return b
}

func Decode(b []byte) (Message, bool) {
	if len(b) != Size || string(b[:8]) != "MLX5EC02" || b[24] > 1 || b[25] > 2 {
		return Message{}, false
	}
	for _, v := range b[9:16] {
		if v != 0 {
			return Message{}, false
		}
	}
	m := Message{b[8], binary.BigEndian.Uint64(b[16:24]), b[24] == 1, b[25]}
	if m.Kind < Hello || m.Kind > State || m.Kind == Hello && m.Nonce != 0 || m.Kind != Hello && m.Nonce == 0 || m.Kind != State && (m.Enabled || m.Admin != 0) {
		return Message{}, false
	}
	return m, true
}

// Host accepts snapshots only for its current challenge. A reconnect or manager
// reset must start a new challenge and revoke the old grant before sending it.
type Host struct {
	nonce   uint64
	enabled bool
	admin   byte
}

func (h *Host) Begin(nonce uint64) Message {
	if nonce == 0 || nonce == h.nonce {
		panic("functioncontrol: challenge must be new and nonzero")
	}
	h.nonce, h.enabled, h.admin = nonce, false, 0
	return Message{Kind: Request, Nonce: nonce}
}
func (h *Host) Revoke()       { h.enabled = false; h.admin = 0 }
func (h *Host) Enabled() bool { return h.enabled }
func (h *Host) Admin() byte   { return h.admin }
func (h *Host) Apply(m Message) bool {
	if m.Kind != State || m.Nonce == 0 || m.Nonce != h.nonce || m.Admin > 2 {
		return false
	}
	h.enabled, h.admin = m.Enabled, m.Admin
	return true
}
