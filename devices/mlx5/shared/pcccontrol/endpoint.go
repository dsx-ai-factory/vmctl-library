// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
// Package pcccontrol transports PPCC between authenticated card functions.
// The native adapter supplies membership and queued, nonblocking delivery.
package pcccontrol

import (
	"bytes"
	"crypto/rand"
	"encoding/binary"
)

const Pending byte = 255
const size = 252
const header = 32

var magic = []byte("VMPCC001")

type Endpoint struct {
	server                   bool
	peer                     string
	epoch, next              uint64
	outgoing, request, reply []byte
	handler                  func(bool, []byte) byte
}

func New(server bool, handler func(bool, []byte) byte) *Endpoint {
	e := &Endpoint{server: server, handler: handler}
	e.Reset()
	return e
}

func nonce() uint64 {
	var b [8]byte
	for {
		if _, err := rand.Read(b[:]); err != nil {
			panic(err)
		}
		if n := binary.BigEndian.Uint64(b[:]); n != 0 {
			return n
		}
	}
}
func packet(kind byte, epoch, token uint64, payload []byte) []byte {
	p := make([]byte, header+len(payload))
	copy(p, magic)
	p[8] = kind
	binary.BigEndian.PutUint64(p[16:], epoch)
	binary.BigEndian.PutUint64(p[24:], token)
	copy(p[header:], payload)
	return p
}
func (e *Endpoint) Reset() {
	e.request, e.reply, e.outgoing = nil, nil, nil
	e.next = nonce()
	e.epoch = 0
	if e.server {
		e.epoch = nonce()
		e.outgoing = packet(1, e.epoch, 0, nil)
	} else {
		e.outgoing = packet(4, 0, 0, nil)
	}
}

// Connect accepts only a unique, connected sibling selected by native membership.
func (e *Endpoint) Connect(peer string) {
	if peer != e.peer {
		e.peer = peer
		e.Reset()
	}
}
func (e *Endpoint) Receive(from string, p []byte) bool {
	if len(p) < 8 || !bytes.Equal(p[:8], magic) {
		return false
	}
	if from == "" || from != e.peer || len(p) < header {
		return true
	}
	if !bytes.Equal(p[11:16], make([]byte, 5)) {
		return true
	}
	epoch, token := binary.BigEndian.Uint64(p[16:]), binary.BigEndian.Uint64(p[24:])
	switch p[8] {
	case 4:
		if e.server && len(p) == header && epoch == 0 && token == 0 && p[9] == 0 && p[10] == 0 {
			e.outgoing = packet(1, e.epoch, 0, nil)
		}
	case 1:
		if e.server || len(p) != header || epoch == 0 || token != 0 || p[9] != 0 || p[10] != 0 {
			return true
		}
		if epoch != e.epoch {
			e.request, e.reply, e.outgoing = nil, nil, nil
			e.epoch = epoch
		}
	case 2:
		if !e.server || epoch != e.epoch || token == 0 || len(p) != header+size || p[9] > 1 || p[10] != 0 {
			return true
		}
		if bytes.Equal(p, e.request) {
			if e.reply != nil {
				e.outgoing = bytes.Clone(e.reply)
			}
			return true
		}
		e.request = bytes.Clone(p)
		e.reply = nil
	case 3:
		if e.server || epoch != e.epoch || len(p) != header+size || e.request == nil || token != binary.BigEndian.Uint64(e.request[24:]) || p[9] != e.request[9] || p[10] == Pending {
			return true
		}
		if e.reply == nil {
			e.reply = bytes.Clone(p)
		}
	}
	return true
}

// Poll runs on the owning frontend event loop; no cross-function DMA occurs.
func (e *Endpoint) Poll(send func(string, []byte) bool) {
	if e.peer == "" {
		return
	}
	if e.server && e.request != nil && e.reply == nil {
		p := bytes.Clone(e.request)
		p[8] = 3
		p[10] = e.handler(p[9] != 0, p[header:])
		if p[10] == Pending {
			return
		}
		e.reply = p
		e.outgoing = bytes.Clone(p)
	}
	if e.outgoing != nil && send(e.peer, e.outgoing) {
		e.outgoing = nil
	}
}

// Exchange retains one ICMD request while the guest polls its hardware busy bit.
func (e *Endpoint) Exchange(write bool, payload []byte) byte {
	if e.server || e.peer == "" || len(payload) != size {
		return 8
	}
	if e.epoch == 0 {
		return Pending
	}
	flag := byte(0)
	if write {
		flag = 1
	}
	if e.request == nil || e.request[9] != flag || !bytes.Equal(payload, e.request[header:]) {
		e.next++
		if e.next == 0 {
			e.next++
		}
		e.request = packet(2, e.epoch, e.next, payload)
		e.request[9] = flag
		e.reply = nil
		e.outgoing = bytes.Clone(e.request)
	}
	if e.reply == nil {
		return Pending
	}
	status := e.reply[10]
	copy(payload, e.reply[header:])
	e.request, e.reply = nil, nil
	return status
}
