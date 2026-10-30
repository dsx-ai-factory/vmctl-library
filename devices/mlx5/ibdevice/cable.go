// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package ibdevice

import (
	"encoding/binary"
	"fmt"
	"time"

	"github.com/nvidia-dev/vmctl/internal/diagnostic"
	"github.com/nvidia-dev/vmctl/pkg/device"
)

const (
	cableHeader = 56
	cableHello  = byte(1)
	cableData   = byte(2)
	cableQueue  = 256
)

type generation struct {
	nonce [16]byte
	epoch uint64
}

// cable is owned by the frontend. The wakeup worker never accesses these fields.
type cable struct {
	peers                                  device.Peers
	port, remotePort                       string
	peer                                   device.PeerID
	local, remote                          generation
	started, transportUp, ready, downPulse bool
	dirty                                  bool
	lastHello                              time.Time
	now                                    func() time.Time
	queue                                  [][]byte
	fault                                  error
	drops                                  uint64
	retired                                [16][16]byte
	nextRetired                            int
}

func newCable(peers device.Peers, port string) *cable {
	remote := "b"
	if port == "b" {
		remote = "a"
	}
	return &cable{peers: peers, port: port, remotePort: remote, now: time.Now}
}

func (c *cable) start(nonce [16]byte) error {
	if nonce == ([16]byte{}) || c.started {
		return failure(diagnostic.CodeInvalidInput, "Invalid InfiniBand cable initialization", c.port, nil)
	}
	c.local = generation{nonce: nonce, epoch: 1}
	c.started, c.dirty = true, true
	return nil
}

func (c *cable) Connected() bool {
	return c.started && c.transportUp && c.ready && !c.downPulse && c.fault == nil
}

func (c *cable) Reset() {
	c.ready, c.downPulse, c.dirty = false, true, true
	c.queue = nil
	if !c.started {
		return
	}
	if c.local.epoch == ^uint64(0) {
		c.fault = failure(diagnostic.CodeConflict, "InfiniBand cable generation is exhausted", c.port, nil)
		return
	}
	c.local.epoch++
}

func (c *cable) Poll() error {
	if c.fault != nil {
		return c.fault
	}
	if !c.started {
		return nil
	}
	c.downPulse = false
	var selected device.PeerInfo
	for _, peer := range c.peers.List() {
		if peer.Port != c.remotePort {
			continue
		}
		if selected.ID != "" {
			return failure(diagnostic.CodeConflict, "InfiniBand cable has multiple opposing attachments", c.port, nil)
		}
		selected = peer
	}
	connected := selected.ID != "" && selected.Connected
	if c.transportUp && (!connected || selected.ID != c.peer) {
		c.Reset()
		if c.fault != nil {
			return c.fault
		}
	}
	if selected.ID != c.peer {
		c.remote = generation{}
		c.peer = selected.ID
		c.ready, c.dirty = false, true
	}
	c.transportUp = connected
	for budget := 0; budget < 64; budget++ {
		message, ok := c.peers.TryReceive()
		if !ok {
			break
		}
		if message.From != c.peer || !connected {
			c.drops++
			continue
		}
		if err := c.accept(message.Data); err != nil {
			return err
		}
	}
	if connected && (c.dirty || c.now().Sub(c.lastHello) >= 100*time.Millisecond) {
		hello := c.envelope(cableHello, nil)
		switch result := c.peers.TrySend(c.peer, hello); result {
		case device.SendQueued:
			c.lastHello, c.dirty = c.now(), false
		case device.SendFull, device.SendDisconnected:
			c.dirty = true
		default:
			return failure(diagnostic.CodeCorrupt, "InfiniBand cable cannot address its authorized peer", c.port, fmt.Errorf("admission result %d", result))
		}
	}
	return nil
}

func (c *cable) accept(data []byte) error {
	if len(data) < cableHeader || len(data) > device.MaxMessageSize || string(data[:4]) != "VMIB" || data[4] != 1 || data[6] != c.remotePort[0] || data[7] != c.port[0] {
		return failure(diagnostic.CodeCorrupt, "Invalid InfiniBand cable envelope", c.port, fmt.Errorf("envelope bytes %d", len(data)))
	}
	source, target := getGeneration(data[8:32]), getGeneration(data[32:56])
	if source.nonce == ([16]byte{}) || source.epoch == 0 {
		return failure(diagnostic.CodeCorrupt, "InfiniBand cable envelope has no source generation", c.port, nil)
	}
	switch data[5] {
	case cableHello:
		if len(data) != cableHeader {
			return failure(diagnostic.CodeCorrupt, "InfiniBand cable hello contains unexpected payload", c.port, nil)
		}
		if source.nonce == c.remote.nonce && source.epoch < c.remote.epoch {
			c.drops++
			return nil
		}
		for _, retired := range c.retired {
			if source.nonce == retired {
				c.drops++
				return nil
			}
		}
		if source != c.remote {
			wasReady := c.ready
			if c.remote.nonce != ([16]byte{}) && source.nonce != c.remote.nonce {
				// A new attachment incarnation must prove receipt of a fresh
				// challenge; replayed old hellos cannot revive old traffic.
				c.Reset()
				if c.fault != nil {
					return c.fault
				}
				c.retired[c.nextRetired] = c.remote.nonce
				c.nextRetired = (c.nextRetired + 1) % len(c.retired)
			}
			c.remote = source
			c.queue = nil
			c.ready, c.dirty = false, true
			c.downPulse = c.downPulse || wasReady
		}
		if target == c.local {
			c.ready = true
		}
	case cableData:
		if len(data) == cableHeader {
			return failure(diagnostic.CodeCorrupt, "InfiniBand cable data packet is empty", c.port, nil)
		}
		if !c.Connected() || source != c.remote || target != c.local || len(c.queue) >= cableQueue {
			c.drops++
			return nil
		}
		// Peers transfers ownership of its received buffer. Retain only this
		// bounded datagram; the model takes ownership when Receive succeeds.
		c.queue = append(c.queue, data[cableHeader:])
	default:
		return failure(diagnostic.CodeCorrupt, "Unsupported InfiniBand cable message type", c.port, fmt.Errorf("message type %d", data[5]))
	}
	return nil
}

func (c *cable) envelope(kind byte, payload []byte) []byte {
	data := make([]byte, cableHeader+len(payload))
	copy(data[:4], "VMIB")
	data[4], data[5], data[6], data[7] = 1, kind, c.port[0], c.remotePort[0]
	putGeneration(data[8:32], c.local)
	putGeneration(data[32:56], c.remote)
	copy(data[cableHeader:], payload)
	return data
}

func getGeneration(data []byte) generation {
	var g generation
	copy(g.nonce[:], data[:16])
	g.epoch = binary.BigEndian.Uint64(data[16:24])
	return g
}

func putGeneration(data []byte, g generation) {
	copy(data[:16], g.nonce[:])
	binary.BigEndian.PutUint64(data[16:24], g.epoch)
}

func (c *cable) Transmit(payload []byte) device.SendResult {
	if len(payload) == 0 || len(payload) > device.MaxMessageSize-cableHeader {
		return device.SendInvalid
	}
	if !c.Connected() {
		return device.SendDisconnected
	}
	return c.peers.TrySend(c.peer, c.envelope(cableData, payload))
}

func (c *cable) Receive() ([]byte, bool) {
	if !c.Connected() || len(c.queue) == 0 {
		return nil, false
	}
	data := c.queue[0]
	c.queue[0] = nil
	c.queue = c.queue[1:]
	return data, true
}
