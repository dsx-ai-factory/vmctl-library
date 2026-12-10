// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"fmt"
	"path/filepath"
	"runtime"
	"slices"
)

func (m *Model) resourceFailure(out []byte, status byte) {
	out[0] = status
	if m.ResourceTrace == nil {
		return
	}
	pc, file, line, ok := runtime.Caller(1)
	site := "unknown"
	if ok {
		site = fmt.Sprintf("%s:%d", filepath.Base(file), line)
		if f := runtime.FuncForPC(pc); f != nil {
			site += " " + f.Name()
		}
	}
	m.ResourceTrace("mlx5 resource-reject status=%#x site=%s counters=%d/%d contexts=%d resources=%d objects=%d umem=%d mkeys=%d cqs=%d tables=%d metadata_headers=%d", status, site, len(m.flowCounters), m.resourceLimit("max_flow_counters", flowCounterLimit), len(m.userContexts), len(m.resources), len(m.objects), len(m.userMemory), len(m.mkeys)+len(m.registeredKeys), len(m.cqs), len(m.tables), len(m.modifyHeaders))
}

func (m *Model) traceResourceInventory() {
	if m.ResourceTrace == nil {
		return
	}
	var rows []string
	add := func(format string, args ...any) { rows = append(rows, fmt.Sprintf(format, args...)) }
	for key, life := range m.resourceLife {
		if life.retired {
			add("retired kind=%#x id=%d uid=%d count=%d incoming=%d", key.kind, key.id, life.owner, life.count, life.incoming)
		}
	}
	for uid := range m.userContexts {
		add("context uid=%d", uid)
	}
	for key, owner := range m.resourceOwners {
		add("resource kind=%#x id=%d uid=%d", key.kind, key.id, owner)
	}
	for id, c := range m.flowCounters {
		if id == c.base {
			add("counter base=%d count=%d uid=%d pd=%d", id, c.count, c.owner, c.pd)
		}
	}

	for id, header := range m.modifyHeaders {
		add("metadata-header id=%d kind=%d uid=%d actions=%d", id, header.kind, header.owner, len(header.actions))
	}
	for port, table := range m.ingressRoots {
		add("ingress-root vport=%d table=%d", port, table)
	}
	for id, table := range m.tables {
		add("table id=%d uid=%d kind=%d vport=%d rtcs=%v groups=%d entries=%d", id, table.owner, table.kind, table.vport, table.rtcs, len(table.groups), len(table.entries))
		for index, e := range table.entries {
			add("entry table=%d index=%d group=%d counter=%d modify_header=%d destination=%d kind=%d action=%#x", id, index, e.group, e.counter, e.modifyHeader, e.destination, e.kind, e.action)
		}
	}
	for key, obj := range m.objects {
		add("queue kind=%#x id=%d uid=%d umem=%d doorbell_umem=%d queue_memory=%d doorbell_memory=%d reserved_pd=%d reserved_cq=%d reserved_xrcd=%d context=%x", key.kind, key.id, obj.owner, obj.umem, obj.doorbellUMEM, obj.queueMemory, obj.doorbellMemory, obj.reservedPD, obj.reservedCQ, obj.reservedXRCD, obj.context[:min(len(obj.context), 64)])
	}
	for id, cq := range m.cqs {
		add("cq id=%d uid=%d umem=%d doorbell_umem=%d", id, cq.owner, cq.umem, cq.doorbellUMEM)
	}
	for id, mem := range m.userMemory {
		add("umem id=%d uid=%d Pages=%d", id, mem.owner, len(mem.Pages))
	}
	for id, key := range m.registeredKeys {
		add("registered_key id=%d uid=%d memory=%d device=%t", id, key.owner, key.memory, key.device)
	}
	for id := range m.mkeys {
		add("mkey id=%d", id)
	}

	for id, meter := range m.meters {
		add("meter id=%d uid=%d", id, meter.owner)
	}
	slices.Sort(rows)
	m.ResourceTrace("mlx5 inventory begin rows=%d", len(rows))
	for _, row := range rows {
		m.ResourceTrace("mlx5 inventory %s", row)
	}
	m.ResourceTrace("mlx5 inventory end")
}

func (m *Model) tracePacketDrop(err error) {
	if m.ResourceTrace != nil {
		m.ResourceTrace("mlx5 packet-drop warning: %v", err)
	}
}

// The firmware/CQE boundary handles validation failures as protocol responses.
// Keep the complete wrapped diagnostic in the existing opt-in error log.
func (m *Model) traceValidationError(err error) {
	if m.ResourceTrace != nil {
		m.ResourceTrace("mlx5 validation-reject: %v", err)
	}
}
