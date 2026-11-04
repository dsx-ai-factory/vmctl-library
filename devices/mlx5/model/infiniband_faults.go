// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/nvidia-dev/vmctl/devices/mlx5/ib/transport"
)

// InfiniBandFaultConfig enables bounded, deterministic receive-side faults for
// guest qualification. It never changes guest completion outcomes directly.
// Management QPs, session controls, and local loopback are excluded.
// Count is a scheduling budget: an unpaired reorder hold can expire without
// applying a fault. Consumers must require an applied=true evidence record.
type InfiniBandFaultConfig struct {
	Mode   string
	Target string
	Count  uint32
	Skip   uint32
	Port   string // Empty applies to this model; native attachment parameters default to b.
}

// InfiniBandFaultStats distinguishes requested fault opportunities from faults
// actually applied. Counters and first-QP binding survive HCA resets. A new
// attachment creates a new injector; reconnecting does not rearm it.
type InfiniBandFaultStats struct {
	Eligible  uint64
	Skipped   uint32
	Scheduled uint32
	Applied   uint32
	Remaining uint32
	Held      bool
	Pending   bool
	Retired   bool
}

type infiniBandFaultPacket struct {
	source, destination                     uint32
	sourceGeneration, destinationGeneration uint64
	psn                                     uint32
	opcode                                  uint8
}

type infiniBandFaults struct {
	config      InfiniBandFaultConfig
	stats       InfiniBandFaultStats
	attachment  string
	bound       bool
	scope       infiniBandFaultPacket
	held, ready []byte
	heldPacket  infiniBandFaultPacket
	deadline    time.Time
	now         func() time.Time
}

const infiniBandReorderHold = 10 * time.Millisecond

func (m *Model) ConfigureInfiniBandFaults(config InfiniBandFaultConfig) error {
	if m.ib == nil || m.enabled {
		return ibFailure("InfiniBand fault injection must be configured before HCA enablement", nil)
	}
	f, err := newInfiniBandFaults(config, m.CaptureAttachment)
	if err != nil {
		return err
	}
	if config.Port != "" && config.Port != m.CaptureAttachment {
		f = nil
	}
	m.ib.faults = f
	if f != nil {
		f.report("configured", false, infiniBandFaultPacket{}, nil)
	}
	return nil
}

func newInfiniBandFaults(c InfiniBandFaultConfig, attachment string) (*infiniBandFaults, error) {
	if c.Port != "" && c.Port != "a" && c.Port != "b" {
		return nil, ibFailure("Unsupported InfiniBand fault port", fmt.Errorf("port %q", c.Port))
	}
	if c.Mode == "" || c.Mode == "off" {
		if c.Target != "" || c.Count != 0 || c.Skip != 0 || c.Port != "" {
			return nil, ibFailure("Disabled InfiniBand fault injection has active parameters", nil)
		}
		return nil, nil
	}
	switch c.Mode {
	case "drop", "duplicate", "reorder", "malformed":
	default:
		return nil, ibFailure("Unsupported InfiniBand fault mode", fmt.Errorf("mode %q", c.Mode))
	}
	switch c.Target {
	case "rc-request", "rc-response", "rc-read-response", "ud":
	default:
		return nil, ibFailure("Unsupported InfiniBand fault target", fmt.Errorf("target %q", c.Target))
	}
	if c.Count < 1 || c.Count > 1024 || c.Skip > 1<<20 {
		return nil, ibFailure("InfiniBand fault limits are outside supported bounds", fmt.Errorf("count %d (1..1024); skip %d (0..1048576)", c.Count, c.Skip))
	}
	return &infiniBandFaults{config: c, attachment: attachment, stats: InfiniBandFaultStats{Remaining: c.Count}, now: time.Now}, nil
}

func (m *Model) InfiniBandFaultStats() InfiniBandFaultStats {
	if m.ib == nil || m.ib.faults == nil {
		return InfiniBandFaultStats{}
	}
	f := m.ib.faults
	stats := f.stats
	stats.Held, stats.Pending = f.held != nil, f.ready != nil
	return stats
}

// candidate is a selection predicate, not a replacement for session/IB parsing.
// Every delivered frame still traverses the normal validators before any DMA.
func (f *infiniBandFaults) candidate(b []byte) (infiniBandFaultPacket, bool) {
	var p infiniBandFaultPacket
	if len(b) < ibSessionHeader+20 || len(b) > ibSessionHeader+4180 || string(b[:8]) != ibSessionMagic || b[8] != ibSessionData || b[9] != 0 {
		return p, false
	}
	header := ibSessionHeader + 8
	if b[ibSessionHeader+1]&15 == 3 {
		header += 40
	}
	if len(b) < header+12 || b[header+1]&15 != 0 {
		return p, false
	}
	p.source, p.destination = binary.BigEndian.Uint32(b[12:16]), binary.BigEndian.Uint32(b[16:20])
	p.sourceGeneration, p.destinationGeneration = binary.BigEndian.Uint64(b[20:28]), binary.BigEndian.Uint64(b[28:36])
	p.psn = binary.BigEndian.Uint32(b[header+8:header+12]) & transport.PSNMask
	if p.source <= 1 || p.destination <= 1 || p.source > transport.PSNMask || p.destination > transport.PSNMask || p.sourceGeneration < 2 || p.destinationGeneration < 2 {
		return p, false
	}
	opcode := b[header]
	p.opcode = opcode
	if f.config.Target == "rc-read-response" {
		if f.config.Mode == "reorder" {
			return p, opcode == transport.OpReadResponseFirst || f.held != nil && (opcode == transport.OpReadResponseMiddle || opcode == transport.OpReadResponseLast)
		}
		return p, opcode >= transport.OpReadResponseFirst && opcode <= transport.OpReadResponseOnly
	}
	target := ""
	switch opcode {
	case transport.OpSendFirst, transport.OpSendMiddle, transport.OpSendLast, transport.OpSendOnly,
		transport.OpWriteFirst, transport.OpWriteMiddle, transport.OpWriteLast, transport.OpWriteOnly, transport.OpReadRequest, transport.OpCompareSwap, transport.OpFetchAdd:
		target = "rc-request"
	case transport.OpReadResponseFirst, transport.OpReadResponseMiddle, transport.OpReadResponseLast, transport.OpReadResponseOnly, transport.OpACK, transport.OpAtomicACK:
		target = "rc-response"
	case transport.OpUDSendOnly:
		target = "ud"
	}
	return p, target == f.config.Target
}

func sameInfiniBandFaultScope(a, b infiniBandFaultPacket) bool {
	return a.source == b.source && a.destination == b.destination && a.sourceGeneration == b.sourceGeneration && a.destinationGeneration == b.destinationGeneration
}

// apply owns at most one held frame and one pending duplicate/reordered frame.
// The caller drains ready before supplying another wire frame. Original bytes
// remain unchanged, including when the selected fault corrupts an IB header.
func (f *infiniBandFaults) apply(data []byte) (out []byte, dropped bool) {
	p, eligible := f.candidate(data)
	if !eligible || f.stats.Retired || f.bound && !sameInfiniBandFaultScope(f.scope, p) {
		return data, false
	}
	f.stats.Eligible++
	if f.held != nil {
		// Retransmitting the same PSN is not proof of out-of-order delivery.
		if p.psn == f.heldPacket.psn {
			return data, false
		}
		f.ready, f.held = f.held, nil
		f.stats.Applied++
		f.report("reorder", true, f.heldPacket, &p.psn)
		return data, false
	}
	if f.stats.Scheduled >= f.config.Count {
		return data, false
	}
	if f.stats.Skipped < f.config.Skip {
		f.stats.Skipped++
		return data, false
	}
	if !f.bound {
		f.bound = true
		f.scope = p
	}
	f.stats.Scheduled++
	f.stats.Remaining = f.config.Count - f.stats.Scheduled
	switch f.config.Mode {
	case "drop":
		f.stats.Applied++
		f.report("drop", true, p, nil)
		return nil, true
	case "duplicate":
		f.ready = bytes.Clone(data)
		f.stats.Applied++
		f.report("duplicate", true, p, nil)
		return data, false
	case "malformed":
		out = bytes.Clone(data)
		// BTH transport-header version is reserved/unsupported in this profile.
		// The existing parser rejects this frame; payload data is never modified.
		header := ibSessionHeader + 8
		if out[ibSessionHeader+1]&15 == 3 {
			header += 40
		}
		out[header+1] |= 1
		f.stats.Applied++
		f.report("malformed", true, p, nil)
		return out, false
	case "reorder":
		f.held = bytes.Clone(data)
		f.heldPacket = p
		f.deadline = f.now().Add(infiniBandReorderHold)
		f.report("reorder_hold", false, p, nil)
		return nil, false
	}
	return data, false
}

func (m *Model) nextInfiniBandInput() ([]byte, bool) {
	f := m.ib.faults
	if f == nil {
		return m.ib.link.Receive()
	}
	if f.ready != nil {
		data := f.ready
		f.ready = nil
		return data, true
	}
	if f.held != nil && !f.now().Before(f.deadline) {
		data := f.held
		f.held = nil
		f.report("reorder_timeout", false, f.heldPacket, nil)
		return data, true
	}
	data, ok := m.ib.link.Receive()
	if !ok {
		return nil, false
	}
	// Do not spend a test's budget on an already stale or undiscovered QP
	// lifetime. The ordinary session parser still owns rejection diagnostics.
	if p, candidate := f.candidate(data); candidate && (m.ib.sessions.peer[p.source] != p.sourceGeneration || m.ib.sessions.local[p.destination] != p.destinationGeneration) {
		return data, true
	}
	out, dropped := f.apply(data)
	if dropped {
		m.recordInfiniBandPacket(false, len(data)-ibSessionHeader, true)
	}
	return out, true
}

func (f *infiniBandFaults) reset(reason string) {
	if f == nil {
		return
	}
	if f.held != nil || f.ready != nil {
		f.report("discard_"+reason, false, f.scope, nil)
	}
	f.held, f.ready = nil, nil
	if f.bound {
		f.stats.Retired = true
	}
}

// Stable machine-readable evidence. Applied is true only when the selected
// packet was actually dropped, duplicated, corrupted, or reordered. No guest
// addresses, memory keys, or payload bytes are recorded.
func (f *infiniBandFaults) report(action string, applied bool, p infiniBandFaultPacket, second *uint32) {
	event := struct {
		Version               int     `json:"version"`
		Attachment            string  `json:"attachment"`
		Mode                  string  `json:"mode"`
		Target                string  `json:"target"`
		Action                string  `json:"action"`
		Applied               bool    `json:"applied"`
		Eligible              uint64  `json:"eligible_packets"`
		Skipped               uint32  `json:"skipped_packets"`
		Scheduled             uint32  `json:"faults_scheduled"`
		TotalApplied          uint32  `json:"faults_applied"`
		Remaining             uint32  `json:"remaining"`
		Source                uint32  `json:"source_qpn"`
		Destination           uint32  `json:"destination_qpn"`
		SourceGeneration      uint64  `json:"source_generation"`
		DestinationGeneration uint64  `json:"destination_generation"`
		PSN                   uint32  `json:"psn"`
		Opcode                uint8   `json:"opcode"`
		SecondPSN             *uint32 `json:"second_psn,omitempty"`
	}{1, f.attachment, f.config.Mode, f.config.Target, action, applied, f.stats.Eligible, f.stats.Skipped, f.stats.Scheduled, f.stats.Applied, f.stats.Remaining, p.source, p.destination, p.sourceGeneration, p.destinationGeneration, p.psn, p.opcode, second}
	data, err := json.Marshal(event)
	if err != nil {
		log.Printf("warning: %v", ibFailure("Cannot encode InfiniBand fault-injection evidence", err))
		return
	}
	log.Printf("mlx5-ib-fault %s", data)
}
