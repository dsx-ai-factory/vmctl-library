// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package model

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/NVIDIA/vmctl/internal/diagnostic"
	"github.com/NVIDIA/vmctl/pkg/device"
)

func checkpointFailure(err error) error {
	return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "mlx5 checkpoint state is invalid", Cause: err}
}

// Freeze preserves guest programming while the native runtime gates callbacks.
// Each VF has its own native checkpoint; SFs share the PF's DMA domain.
func (m *Model) Freeze(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return checkpointFailure(err)
	}
	if m.multi != nil && (m.multi.pending != nil || m.multi.active()) {
		return checkpointFailure(fmt.Errorf("cannot checkpoint a negotiated or transitioning multiport switch"))
	}
	if m.ib != nil || m.preboot.Active {
		return checkpointFailure(fmt.Errorf("checkpoint requires Ethernet runtime mode"))
	}
	if m.completionRetry != nil {
		m.completionRetry.Stop()
		m.completionRetry = nil
	}
	for i := range m.sfs {
		if child := m.sfs[i].model; child != nil {
			if err := child.Freeze(ctx); err != nil {
				return err
			}
		}
	}
	return nil
}

// Serialize explicitly selects persistent model fields in checkpoint_codec.go.
// Graph references preserve shared steering entries, counter objects and queue
// identities; no native pointer, mutex, worker or host handle is serialized.
func (m *Model) Serialize() (json.RawMessage, error) {
	g := &checkpointEncoder{ids: map[any]int{}}
	root, err := saveModel(g, m)
	if err != nil {
		return nil, checkpointFailure(err)
	}
	data, err := json.Marshal(checkpointGraph{Root: root, Nodes: g.nodes})
	if err != nil {
		return nil, checkpointFailure(err)
	}
	return data, nil
}

func (m *Model) Deserialize(data json.RawMessage) error {
	var snapshot checkpointGraph
	if err := json.Unmarshal(data, &snapshot); err != nil {
		return checkpointFailure(err)
	}
	if snapshot.Root < 1 || snapshot.Root > len(snapshot.Nodes) || snapshot.Nodes[snapshot.Root-1].Kind != "Model" {
		return checkpointFailure(fmt.Errorf("missing root model"))
	}
	// Root back-references point at the existing model, retaining its host DMA,
	// notifier and callbacks. Nothing mutates it until decoding has succeeded.
	g := &checkpointDecoder{nodes: snapshot.Nodes, values: map[int]any{snapshot.Root: m}}
	var root checkpointModel
	if err := json.Unmarshal(snapshot.Nodes[snapshot.Root-1].Data, &root); err != nil {
		return checkpointFailure(err)
	}
	restored, err := decodeModel(g, root)
	if err != nil {
		return checkpointFailure(err)
	}
	locked := map[*meterObject]bool{}
	for _, v := range g.values {
		if evaluation, ok := v.(*flowEvaluation); ok {
			for meter := range evaluation.meters {
				if meter == nil || locked[meter] {
					return checkpointFailure(fmt.Errorf("invalid meter transaction ownership"))
				}
				locked[meter] = true
			}
		}
	}
	if restored.vfLimit > MaxVFs || restored.vfCount > MaxVFs || restored.vfLimit > restored.vfCount {
		return checkpointFailure(fmt.Errorf("invalid SR-IOV capacity"))
	}
	// FDB and SF allocation leases belong to the current peer transport. Give restored
	// objects fresh leases before publishing them to that transport.
	var leases [MaxSFs]uint64
	var lastLease uint64
	if x := m.multi; x != nil {
		lastLease = x.nextLease
		for id, ft := range restored.tables {
			if ft != nil && ft.egressRoot {
				if id == 0 || ft.kind != 2 || ft.owner != 0 || restored.egressRoots[ft.vport] != 0 {
					return checkpointFailure(fmt.Errorf("invalid egress root %d for vport %d", id, ft.vport))
				}
				if restored.egressRoots == nil {
					restored.egressRoots = make(map[uint16]uint32)
				}
				restored.egressRoots[ft.vport] = id
			}
			if ft != nil && ft.kind == 4 && ft.owner == 0 {
				if lastLease == ^uint64(0) {
					return checkpointFailure(fmt.Errorf("exhausted FDB allocation leases"))
				}
				lastLease++
				ft.lease = lastLease
			}
		}
		for i, sf := range restored.sfs {
			if sf.model != nil {
				if lastLease == ^uint64(0) {
					return checkpointFailure(fmt.Errorf("exhausted FDB and SF allocation leases"))
				}
				lastLease++
				leases[i] = lastLease
			}
		}
	}
	// The peer transport and links belong to this process, not the saved graph.
	oldHost := m.hostFunctions
	applyCheckpointModel(m, &restored)
	if m.hostFunctions != nil && oldHost != nil {
		m.hostFunctions.peers = oldHost.peers
		m.hostFunctions.subscription = oldHost.subscription
		m.hostFunctions.subscribeAttempted = oldHost.subscribeAttempted
		m.hostFunctions.links = oldHost.links
	}
	if m.hostFunctions != nil {
		m.hostFunctions.restorePending = m.embedded
	}
	if x := m.multi; x != nil {
		m.egressRoots = restored.egressRoots
		x.sfLease, x.nextLease, x.dirty = leases, lastLease, true
	}
	m.rebindCheckpointChildren()
	for meter := range locked {
		meter.mu.Lock()
	}
	for _, v := range g.values {
		if model, ok := v.(*Model); ok {
			model.rebuildCheckpointIndexes()
		}
	}
	return nil
}

func (m *Model) Resume(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return checkpointFailure(err)
	}
	// Reconcile queues and fresh link capacity after reconnect. Existing work
	// retains queue consumers and ownership; no guest programming is replayed.
	if m.notifier != nil {
		m.notifier.Notify()
	}
	return nil
}

// RebindHostFunctions installs fresh transport capabilities without changing
// the restored policy or reinitializing active guest functions.
func (m *Model) RebindHostFunctions(peers device.Peers) {
	if m.hostFunctions != nil {
		m.hostFunctions.peers = peers
		m.hostFunctions.dirty = true
		m.hostFunctions.hello = true
	}
}

func (m *Model) rebindCheckpointChildren() {
	for i := range m.sfs {
		sf := &m.sfs[i]
		if child := sf.model; child != nil {
			child.parent, child.sf = m, sf
			child.memory, child.notifier = m.memory, m.notifier
			child.statistics, child.stats = m.statistics, m.stats
			child.firmwareReady, child.hostPrivilege = m.firmwareReady, m.hostPrivilege
			child.RegisterAccess = m.RegisterAccess
			child.link = &sfPacketLink{parent: m, function: child.function, stats: child.stats}
			child.CaptureAttachment, child.Trace = m.CaptureAttachment, m.Trace
			child.ResourceTrace, child.ResourceTraceAll = m.ResourceTrace, m.ResourceTraceAll
		}
	}
	if h := m.hostFunctions; h != nil {
		h.dirty, h.hello = true, true
		for i, port := range h.ports {
			if port != nil {
				port.link = h.links[i]
			}
		}
	}
}

func (m *Model) rebuildCheckpointIndexes() {
	m.activeRQT, m.activeSTCUsage = nil, nil
	seen := map[*hwsEntry]bool{}
	for _, leaf := range m.hwsLeaves {
		if leaf == nil {
			continue
		}
		visit := func(entry *hwsEntry) {
			if entry != nil && !seen[entry] {
				seen[entry] = true
				m.trackSTC(entry)
				m.trackHWSRQT(entry)
			}
		}
		for _, entry := range leaf.entries {
			visit(entry)
		}
		for _, entry := range leaf.indexed {
			visit(entry)
		}
		for _, entry := range leaf.slots {
			visit(entry)
		}
	}
	m.packetDMA = new(packetDMAScratch)
}
