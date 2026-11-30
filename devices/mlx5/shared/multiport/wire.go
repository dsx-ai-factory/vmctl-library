// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package multiport

import (
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"github.com/NVIDIA/vmctl/pkg/device"
	"time"
)

const wireHeader = 32
const maxFrame = 9700 + 22

var _ [device.MaxMessageSize - wireHeader - maxFrame]byte

const wireMagic = "VMESW001"

// Wire carries terminal uplink packets between unique native sibling managers.
// Membership is supplied by the native adapter, never by guest packet content.
// Both incarnation nonces are checked so reset cannot replay queued traffic.
// All methods and the delivery callback run on the owning frontend event loop.
type Wire struct {
	restoreCheckpoint                   *Checkpoint
	packetBuffer                        []byte
	rootPending                         *RootOperation
	rootSequence, rootAck, rootReceived uint64
	rootReceivedTable                   uint32
	rootStatus                          byte
	rootDeadline                        time.Time
	bindRoot                            func(uint32, uint64) byte
	peer                                string
	local, remote, generation           uint64
	ready, hello, ack                   bool
	buffer                              []byte
	deliver                             func([]byte)
	deliverPacket                       func(Packet)
}

func NewWire(deliver func([]byte)) (*Wire, error) {
	var seed [8]byte
	if _, err := rand.Read(seed[:]); err != nil {
		return nil, err
	}
	w := &Wire{local: binary.BigEndian.Uint64(seed[:]), deliver: deliver}
	w.Reset()
	return w, nil
}

func (w *Wire) Reset() {
	w.restoreCheckpoint = nil
	w.resetRoots()
	w.local++
	if w.local == 0 {
		w.local++
	}
	w.generation++
	w.remote, w.ready, w.hello, w.ack = 0, false, true, false
}

func (w *Wire) Connect(peer string) {
	if s := w.restoreCheckpoint; s != nil {
		if peer == "" || peer == s.Peer {
			if peer != w.peer {
				w.local++
				if w.local == 0 {
					w.local++
				}
				w.remote, w.ready, w.hello, w.ack = 0, false, true, false
			}
			w.peer = peer
			return
		}
	}
	if peer != w.peer {
		w.peer = peer
		w.Reset()
	}
}

func (w *Wire) Epoch() uint64 {
	if w.peer == "" || !w.ready {
		return 0
	}
	return w.generation
}

func (w *Wire) packet(kind byte, frame []byte) []byte {
	n := wireHeader + len(frame)
	if cap(w.buffer) < n {
		w.buffer = make([]byte, n)
	} else {
		w.buffer = w.buffer[:n]
	}
	clear(w.buffer[:wireHeader])
	copy(w.buffer, wireMagic)
	w.buffer[8] = kind
	binary.BigEndian.PutUint64(w.buffer[16:], w.local)
	if kind != 1 && kind != 7 {
		binary.BigEndian.PutUint64(w.buffer[24:], w.remote)
	}
	copy(w.buffer[wireHeader:], frame)
	return w.buffer
}

// Poll retries handshake messages under transport backpressure. The sender
// must copy/consume its borrowed packet before returning SendQueued.
func (w *Wire) Poll(send func(string, []byte) device.SendResult) {
	defer w.pollRoots(send)
	if w.peer == "" {
		return
	}
	if w.hello {
		var hello []byte
		if s := w.restoreCheckpoint; s != nil {
			var evidence [16]byte
			binary.BigEndian.PutUint64(evidence[:], s.Local)
			binary.BigEndian.PutUint64(evidence[8:], s.Remote)
			hello = w.packet(7, evidence[:])
		} else {
			hello = w.packet(1, nil)
		}
		if send(w.peer, hello) != device.SendQueued {
			return
		}
		w.hello = false
	}
	if w.ack && send(w.peer, w.packet(2, nil)) == device.SendQueued {
		w.ack = false
	}
}

func (w *Wire) Send(frame []byte, send func(string, []byte) device.SendResult) device.SendResult {
	if w.Epoch() == 0 {
		return device.SendDisconnected
	}
	if len(frame) < 14 || len(frame) > maxFrame {
		return device.SendInvalid
	}
	return send(w.peer, w.packet(3, frame))
}

// Receive reports whether the packet belongs to this protocol, including
// rejected packets. Callers retain ownership of the supplied buffer.
func (w *Wire) Receive(from string, p []byte) bool {
	if len(p) < 8 || !bytes.Equal(p[:8], []byte(wireMagic)) {
		return false
	}
	if from == "" || from != w.peer || len(p) < wireHeader || !zero(p[9:16]) {
		return true
	}
	remote, local := binary.BigEndian.Uint64(p[16:]), binary.BigEndian.Uint64(p[24:])
	if remote == 0 {
		return true
	}
	switch p[8] {
	case 7:
		if local == 0 {
			w.receiveCheckpoint(from, p)
		}
	case 1:
		if len(p) != wireHeader || local != 0 {
			return true
		}
		// A peer that has completed its half of the checkpoint handshake may
		// retransmit an ordinary hello with the already-proven fresh nonce.
		if w.restoreCheckpoint != nil && remote != w.remote {
			return true // Only the captured-pair proof can introduce a fresh peer.
		}
		if remote != w.remote {
			w.resetRoots()
			w.remote, w.ready, w.hello = remote, false, true
			w.generation++
		}
		w.ack = true
	case 2:
		if len(p) == wireHeader && local == w.local && remote == w.remote {
			w.ready = true
			w.hello = false
			w.restoreCheckpoint = nil
		}
	case 5, 6:
		if w.Epoch() != 0 && local == w.local && remote == w.remote {
			w.receiveRoot(p[8], p[wireHeader:])
		}
	case 4:
		if w.Epoch() != 0 && local == w.local && remote == w.remote && w.deliverPacket != nil {
			if packet, ok := DecodePacket(p[wireHeader:]); ok {
				w.deliverPacket(packet)
			}
		}
	case 3:
		if w.Epoch() != 0 && local == w.local && remote == w.remote &&
			len(p) >= wireHeader+14 && len(p) <= wireHeader+maxFrame && w.deliver != nil {
			w.deliver(p[wireHeader:])
		}
	}
	return true
}

// SetPacketReceiver installs the event-loop callback for typed steering packets.
func (w *Wire) SetPacketReceiver(deliver func(Packet)) { w.deliverPacket = deliver }
func (w *Wire) SendPacket(p Packet, send func(string, []byte) device.SendResult) device.SendResult {
	if w.Epoch() == 0 {
		return device.SendDisconnected
	}
	payload, ok := p.Encode(w.packetBuffer)
	if !ok {
		return device.SendInvalid
	}
	w.packetBuffer = payload
	return send(w.peer, w.packet(4, payload))
}
