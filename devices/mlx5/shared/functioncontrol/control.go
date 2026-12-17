// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

// Package functioncontrol defines the bounded host-enable and policy exchange between
// separately scheduled PCI functions. It owns no DMA and trusts no peer identity:
// the caller must authenticate the sender using runtime membership first.
package functioncontrol

import "encoding/binary"

const (
	Hello   byte = 1
	Request byte = 2
	State   byte = 3
	Size         = 28
)

type Message struct {
	AdaptiveRetry bool
	TxWindow      bool
	Kind          byte
	Nonce         uint64
	Enabled       bool
	Admin         byte // 0=down, 1=up, 2=auto; only meaningful for State.
}

func (m Message) Encode() [Size]byte {
	var b [Size]byte
	copy(b[:8], "MLX5EC04")
	b[8] = m.Kind
	binary.BigEndian.PutUint64(b[16:24], m.Nonce)
	if m.Enabled {
		b[24] = 1
	}
	b[25] = m.Admin
	if m.AdaptiveRetry {
		b[26] = 1
	}
	if m.TxWindow {
		b[27] = 1
	}
	return b
}

func Decode(b []byte) (Message, bool) {
	if len(b) != Size || string(b[:8]) != "MLX5EC04" || b[24] > 1 || b[25] > 2 || b[26] > 1 || b[27] > 1 {
		return Message{}, false
	}
	for _, v := range b[9:16] {
		if v != 0 {
			return Message{}, false
		}
	}
	m := Message{Kind: b[8], Nonce: binary.BigEndian.Uint64(b[16:24]), Enabled: b[24] == 1, Admin: b[25], AdaptiveRetry: b[26] == 1, TxWindow: b[27] == 1}
	if m.Kind < Hello || m.Kind > State || m.Kind == Hello && m.Nonce != 0 || m.Kind != Hello && m.Nonce == 0 || m.Kind != State && (m.Enabled || m.Admin != 0 || m.AdaptiveRetry || m.TxWindow) {
		return Message{}, false
	}
	return m, true
}

// Host accepts snapshots only for its current challenge. A reconnect or manager
// reset must start a new challenge and revoke the old grant before sending it.
type Host struct {
	adaptiveRetry bool
	txWindow      bool
	nonce         uint64
	enabled       bool
	admin         byte
}

func (h *Host) Begin(nonce uint64) Message {
	if nonce == 0 || nonce == h.nonce {
		panic("functioncontrol: challenge must be new and nonzero")
	}
	h.nonce, h.enabled, h.admin, h.adaptiveRetry, h.txWindow = nonce, false, 0, false, false
	return Message{Kind: Request, Nonce: nonce}
}
func (h *Host) Revoke()             { h.enabled = false; h.admin = 0; h.adaptiveRetry = false; h.txWindow = false }
func (h *Host) TxWindow() bool      { return h.txWindow }
func (h *Host) AdaptiveRetry() bool { return h.adaptiveRetry }
func (h *Host) Enabled() bool       { return h.enabled }
func (h *Host) Admin() byte         { return h.admin }
func (h *Host) Apply(m Message) bool {
	if m.Kind != State || m.Nonce == 0 || m.Nonce != h.nonce || m.Admin > 2 {
		return false
	}
	h.enabled, h.admin, h.adaptiveRetry, h.txWindow = m.Enabled, m.Admin, m.AdaptiveRetry, m.TxWindow
	return true
}
