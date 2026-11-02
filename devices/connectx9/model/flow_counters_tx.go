// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package model

type flowEvaluation struct {
	firstCounter *flowCounter // common single-counter transaction needs no slice allocation
	counters     []*flowCounter
	octets       uint64
}

func (e *flowEvaluation) commit() {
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
	evaluation *flowEvaluation
}

func (e *flowWalkEffects) apply(m *Model, entry *flowEntry, match *[512]byte) {
	if counter := m.flowCounters[entry.counter]; counter != nil {
		if e.evaluation.firstCounter == nil {
			e.evaluation.firstCounter = counter
		} else {
			e.evaluation.counters = append(e.evaluation.counters, counter)
		}
	}
}
