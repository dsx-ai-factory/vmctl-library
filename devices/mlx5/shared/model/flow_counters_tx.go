// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"encoding/binary"
	"time"
)

type flowEvaluation struct {
	now                time.Time
	meters             map[*meterObject][2]meterCredit
	metadata           [32]byte
	registerB, flowTag uint32
	firstCounter       *flowCounter // common single-counter transaction needs no slice allocation
	counters           []*flowCounter
	octets             uint64
}

func (e *flowEvaluation) commit() {
	for meter, credits := range e.meters {
		meter.credit = credits
		meter.mu.Unlock()
	}
	e.meters = nil
	if counter := e.firstCounter; counter != nil {
		counter.packets++
		counter.octets += e.octets
	}
	for _, counter := range e.counters {
		counter.packets++
		counter.octets += e.octets
	}
	e.firstCounter = nil
	e.counters = nil
}

type flowWalkEffects struct {
	applyMeters bool
	evaluation  *flowEvaluation
}

func (e *flowWalkEffects) apply(m *Model, entry *flowEntry, match *[512]byte, packet *flowPacket) {
	if action := entry.meter; e.applyMeters && action != nil {
		object := m.meters[action.id]
		color := uint64(0)
		if object != nil {
			credits, exists := e.evaluation.meters[object]
			if !exists {
				object.mu.Lock()
				credits = object.credit
			}
			parameters := object.data[int(action.index)*32 : int(action.index+1)*32]
			if parameters[0]&0x80 == 0 {
				color = 2
				// A disabled slot has no tentative state to publish. Preserve any
				// reservation already held for the object's other slot.
				if !exists {
					object.mu.Unlock()
				}
			} else {
				cost := float64(128) // Hardware PPS mode charges 128 bytes per packet.
				if parameters[0]&3 == 0 {
					cost = float64(e.evaluation.octets)
					if packet != nil {
						cost = float64(meterIPBytes(packet.frame))
					}
				}
				next, green := credits[action.index].consume(parameters, cost, e.evaluation.now)
				credits[action.index] = next
				if e.evaluation.meters == nil {
					e.evaluation.meters = make(map[*meterObject][2]meterCredit)
				}
				e.evaluation.meters[object] = credits
				if green {
					color = 2
				}
			}
		}
		offset := 192 + 16 + 4*(7-int(action.register))
		value := binary.BigEndian.Uint32(match[offset : offset+4])
		mask := action.colorMask
		if mask == 0 {
			mask = 3
		} // Existing kernel rule contract.
		binary.BigEndian.PutUint32(match[offset:offset+4], value&^mask|uint32(color))
	}
	if counter := m.flowCounters[entry.counter]; counter != nil {
		if e.evaluation.firstCounter == nil {
			e.evaluation.firstCounter = counter
		} else {
			e.evaluation.counters = append(e.evaluation.counters, counter)
		}
	}
}

// discard releases reservations without charging speculative packet work.
// Callers must finish each evaluation with commit or discard, including errors.
func (e *flowEvaluation) discard() {
	for meter := range e.meters {
		meter.mu.Unlock()
	}
	e.meters = nil
	e.firstCounter = nil
	e.counters = nil
}

type meterAction struct {
	id              uint32
	colorMask       uint32
	index, register byte
}
