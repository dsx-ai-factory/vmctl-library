// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package model

import (
	sfstate "github.com/NVIDIA/vmctl/devices/mlx5/shared/subfunction"

	"github.com/NVIDIA/vmctl/internal/diagnostic"
)

const (
	// The board profile exposes 63 functions in a power-of-two PCI aperture.
	MaxSFs             = 63
	SFBaseID           = 0x8000
	SFBARSize          = 1 << 30
	ConnectX9SFBARSize = 64 * BARSize
	opAllocSF          = sfstate.Alloc
	opDeallocSF        = sfstate.Dealloc
	opQueryVHCA        = sfstate.Query
	opModifyVHCA       = sfstate.Modify
	sfInvalid          = sfstate.Invalid
	sfAllocated        = sfstate.Allocated
	sfActive           = sfstate.Active
	sfInUse            = sfstate.InUse
	sfTeardown         = sfstate.Teardown
)

// An SF shares its parent's PCI DMA domain and MSI-X table, but owns its
// command queue, UAR window and every firmware resource. The PF alone controls
// allocation and activation. These are volatile HCA resources, like queues;
// OS configuration recreates them after a device reset.
type subfunction struct {
	sfstate.State
	model *Model
}

// ConfigureSFGeometry fixes allocation limits and physical slot spacing before
// native declaration. The reserved BAR covers the bounded maximum profile.
func (m *Model) ConfigureSFGeometry(count uint16, logSizeKiB uint8) error {
	g := sfstate.Geometry{Count: count, LogSizeKiB: logSizeKiB}
	if err := g.Validate(); err != nil {
		return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "invalid BF4 SF geometry", Cause: err}
	}
	if m.connectX9 || m.parent != nil || m.enabled || m.sfSupported {
		return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "SF geometry must be configured before SF declaration"}
	}
	m.sfCount, m.sfLogSizeKiB = count, logSizeKiB
	return nil
}
func (m *Model) SFGeometry() sfstate.Geometry {
	if m.sfCount == 0 {
		return sfstate.Geometry{Count: MaxSFs, LogSizeKiB: 10}
	}
	return sfstate.Geometry{Count: m.sfCount, LogSizeKiB: m.sfLogSizeKiB}
}

// DeclareSFs reserves the BAR2 windows before the DPU PF is initialized.
func (m *Model) DeclareSFs() error {
	if m.parent != nil || !m.embedded || m.enabled || m.sfSupported {
		return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "mlx5 SF windows require one declaration on an uninitialized PF"}
	}
	m.sfSupported = true
	m.caps = m.maximumCaps()
	return nil
}

func (m *Model) sfFor(function uint16) *subfunction {
	index, valid := sfstate.Index(function, SFBaseID, int(m.SFGeometry().Count))
	if !m.sfSupported || !valid {
		return nil
	}
	return &m.sfs[index]
}

func (m *Model) ReadSF(offset uint64, size uint32) uint64 {
	index, local, valid := m.SFGeometry().Slot(offset)
	if !valid {
		return 0
	}
	sf := &m.sfs[index]
	if sf.model == nil || sf.Value < sfActive {
		return 0
	}
	return sf.model.Read(local, size)
}

func (m *Model) WriteSF(offset, value uint64, size uint32) error {
	index, local, valid := m.SFGeometry().Slot(offset)
	if !valid {
		return nil
	}
	sf := &m.sfs[index]
	if sf.model == nil || sf.Value < sfActive {
		return nil
	}
	return sf.model.Write(local, value, size)
}

func (m *Model) sfCommand(op uint16, in, out []byte) error {
	request, status := sfstate.Decode(op, in, len(out))
	if status != 0 {
		m.resourceFailure(out, status)
		return nil
	}
	if !m.sfSupported || !m.eswitchManager {
		m.resourceFailure(out, 2)
		return nil
	}
	if !m.initialized {
		m.resourceFailure(out, 4)
		return nil
	}
	function := request.Function
	sf := m.sfFor(function)
	if sf == nil || !allZero(in[2:10]) {
		m.resourceFailure(out, 3)
		return nil
	}
	switch op {
	case opAllocSF:
		if !allZero(in[12:]) {
			m.resourceFailure(out, 3)
			return nil
		}
		if sf.Value != sfInvalid {
			m.resourceFailure(out, 4)
			return nil
		}
		child, err := newModel(m.memory, m.connectX9)
		if err != nil {
			return err
		}
		child.parent, child.function, child.sf = m, function, sf
		child.resourceLimits = m.resourceLimits
		// Derive SF defaults from the full parent/function identity so nearby
		// cards and CX9 plane bits do not create overlapping address ranges.
		// Resets retain MACs programmed through MODIFY_NIC_VPORT_CONTEXT.
		child.SetMAC(sfstate.MAC(m.port.mac, function))
		child.SetStatistics(m.statistics)
		child.deviceGUID = m.deviceGUID
		child.plane = m.plane
		child.SetNotifier(m.notifier)
		child.link = &sfPacketLink{parent: m, function: function}
		child.CaptureAttachment = m.CaptureAttachment
		child.Trace = m.Trace
		child.ResourceTrace = m.ResourceTrace
		child.ResourceTraceAll = m.ResourceTraceAll
		child.resetResources()
		sf.model = child
		return m.setSFState(function, sfAllocated)
	case opDeallocSF:
		if m.sfReferenced(function) {
			m.resourceFailure(out, 6)
			return nil
		}
		for _, table := range m.tables {
			if table.kind == 3 && table.vport == function {
				m.resourceFailure(out, 6)
				return nil
			}
		}
		if !allZero(in[12:]) {
			m.resourceFailure(out, 3)
			return nil
		}
		if sf.Value != sfAllocated {
			m.resourceFailure(out, 4)
			return nil
		}
		sf.model.Reset()
		sf.model, sf.Number = nil, 0
		return m.setSFState(function, sfInvalid)
	case opQueryVHCA:
		sf.WriteQuery(out)
		delete(m.sfEvents, function)
	case opModifyVHCA:
		duplicate := false
		for i := range m.sfs {
			other := &m.sfs[i]
			if other != sf && other.Value != sfInvalid && other.Number == request.Number {
				duplicate = true
			}
		}
		if status := sf.ApplyModify(request, duplicate); status != 0 {
			m.resourceFailure(out, status)
			return nil
		}
		if request.Fields&1 != 0 {
			return m.notifySFState(function)
		}

	}
	return nil
}

func (m *Model) setSFState(function uint16, state byte) error {
	sf := m.sfFor(function)
	if !sf.Set(state) {
		return nil
	}
	m.publishSFInitSegment(int(function - SFBaseID))
	if f := m.multiportForward; f != nil {
		// A detached SF driver invalidates packets and rules leased to its old
		// incarnation even when no inventory poll observes the intermediate state.
		if state == sfAllocated || state == sfInvalid {
			delete(f.targets, multiportTargetKey{deliver: true, id: uint32(function)})
		}
		if m.notifier != nil {
			m.notifier.Notify()
		}
	}
	if state == sfAllocated || state == sfInvalid {
		// A recycled function must never receive packets queued for its previous
		// driver, while other functions retain their queued traffic.
		if sf.model != nil {
			sf.model.discardLinkPackets()
			sf.model.stats.Queue(0)
		}
	}
	return m.notifySFState(function)
}

func (m *Model) notifySFState(function uint16) error {
	sf := m.sfFor(function)
	if sf == nil {
		return nil
	}
	data, pending := sf.Event(function)
	if !pending {
		delete(m.sfEvents, function)
		return nil
	}
	targets, exists := m.sfEvents[function]
	if !exists {
		targets = make(map[byte]*eventQueue)
		for id, eq := range m.eqs {
			if eq.mask[0]&(1<<15) != 0 {
				targets[id] = eq
			}
		}
		m.sfEvents[function] = targets
	}
	for id, eq := range targets {
		if m.eqs[id] != eq {
			delete(targets, id)
			continue
		}
		if eq.producer-eq.consumer >= uint32(1)<<eq.LogSize {
			continue
		}
		if err := m.emitEvent(eq, 0xf, 0, data); err != nil {
			return err
		}
		delete(targets, id)
	}
	if len(targets) == 0 {
		sf.AckEvent()
		delete(m.sfEvents, function)
	}

	return nil
}

func (m *Model) enableSF(function uint16, enable bool, out []byte) error {
	sf := m.sfFor(function)
	if sf == nil || sf.model == nil {
		m.resourceFailure(out, 3)
		return nil
	}
	if !m.initialized {
		m.resourceFailure(out, 4)
		return nil
	}
	next, status := sf.Control(enable)
	if status != 0 {
		m.resourceFailure(out, status)
		return nil
	}
	if next == sfAllocated {
		sf.model.Reset()
	}
	return m.setSFState(function, next)
}
