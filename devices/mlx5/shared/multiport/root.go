// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package multiport

import (
	"encoding/binary"
	"github.com/NVIDIA/vmctl/pkg/device"
	"time"
)

type RootOperation struct {
	done   bool
	status byte
	epoch  uint64
	id     uint64
	table  uint32
	sent   bool
}

func (r *RootOperation) Result() (byte, bool) { return r.status, r.done }

// BindRoot serializes root changes; table zero releases the peer reference.
// A failed send retains the operation for Poll to retry under backpressure.
func (w *Wire) BindRoot(table uint32) *RootOperation {
	r := &RootOperation{epoch: w.Epoch(), table: table}
	if r.epoch == 0 {
		r.done, r.status = true, 8
		return r
	}
	if w.rootPending != nil {
		r.done, r.status = true, 6
		return r
	}
	w.rootSequence++
	r.id = w.rootSequence
	w.rootPending = r
	w.rootDeadline = time.Now().Add(10 * time.Second)
	return r
}
func (w *Wire) SetRootReceiver(bind func(uint32, uint64) byte) { w.bindRoot = bind }
func (w *Wire) resetRoots() {
	if r := w.rootPending; r != nil {
		r.done, r.status = true, 8
		w.rootPending = nil
	}
	w.rootAck, w.rootReceived, w.rootReceivedTable = 0, 0, 0
}
func (w *Wire) pollRoots(send func(string, []byte) device.SendResult) {
	if w.Epoch() == 0 {
		return
	}
	if w.rootAck != 0 {
		var payload [16]byte
		binary.BigEndian.PutUint64(payload[:8], w.rootAck)
		payload[8] = w.rootStatus
		if send(w.peer, w.packet(6, payload[:])) == device.SendQueued {
			w.rootAck = 0
		}
	}
	if r := w.rootPending; r != nil {
		if r.epoch != w.Epoch() {
			r.done, r.status = true, 8
			w.rootPending = nil
			return
		}
		if time.Now().After(w.rootDeadline) {
			w.Reset()
			return
		}
		if !r.sent {
			var payload [16]byte
			binary.BigEndian.PutUint64(payload[:8], r.id)
			binary.BigEndian.PutUint32(payload[8:12], r.table)
			if send(w.peer, w.packet(5, payload[:])) == device.SendQueued {
				r.sent = true
				w.rootDeadline = time.Now().Add(10 * time.Second)
			}
		} else if time.Now().After(w.rootDeadline) {
			// Renew the transport incarnation so a late ACK cannot resurrect authority.
			w.Reset()
		}
	}
}
func (w *Wire) receiveRoot(kind byte, p []byte) {
	if len(p) != 16 {
		return
	}
	id := binary.BigEndian.Uint64(p[:8])
	if id == 0 {
		return
	}
	if kind == 6 {
		if !zero(p[9:]) {
			return
		}
		if r := w.rootPending; r != nil && r.id == id && r.epoch == w.Epoch() {
			r.status, r.done = p[8], true
			w.rootPending = nil
		}
		return
	}
	if !zero(p[12:]) {
		return
	}
	table := binary.BigEndian.Uint32(p[8:12])
	if table > 0xffffff {
		return
	}
	if id < w.rootReceived {
		return
	}
	if id == w.rootReceived && table != w.rootReceivedTable {
		return
	}
	if id > w.rootReceived {
		w.rootStatus = 2
		if w.bindRoot != nil {
			w.rootStatus = w.bindRoot(table, id)
		}
		w.rootReceived, w.rootReceivedTable = id, table
	}
	w.rootAck = id
}

func (r *RootOperation) Token() uint64 { return r.id }
