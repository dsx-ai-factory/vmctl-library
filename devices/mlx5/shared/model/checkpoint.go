// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: MIT
package model

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"time"

	"github.com/NVIDIA/vmctl/devices/mlx5/shared/checkpointdata"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/checkpointjson"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/mpesw"

	portqos "github.com/NVIDIA/vmctl/devices/mlx5/shared/qos"
	"github.com/NVIDIA/vmctl/internal/diagnostic"
)

func checkpointFailure(err error) error {
	return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "mlx5 checkpoint state is invalid", Cause: err}
}

// CheckpointReady rejects execution engines whose state does not yet have a
// codec. It never resets hardware or silently discards guest resources.
func (m *Model) CheckpointReady() error { return m.checkpointReady(m) }
func (m *Model) checkpointReady(runtime *Model) error {
	switch {
	case m.firmwareStatus.Load()&1 != 0:
		return checkpointFailure(fmt.Errorf("checkpoint requires a completed firmware reset"))
	case m.preboot.Active:
		return checkpointFailure(fmt.Errorf("checkpoint requires Ethernet runtime mode"))
	case m.pendingCommand != nil || len(m.pendingPeerCommands) != 0 || m.rootReplacement != nil:
		return checkpointFailure(fmt.Errorf("checkpoint requires completed firmware commands"))
	case m == runtime && m.multiportForward != nil && m.multiportForward.enabled && !runtime.multiportForwardingActive():
		return checkpointFailure(fmt.Errorf("checkpoint requires connected multiport siblings"))
	}
	if m == runtime {
		if err := m.checkpointMultiportReady(); err != nil {
			return checkpointFailure(err)
		}
	}
	if err := m.validateCheckpointDPA(runtime); err != nil {
		return checkpointFailure(err)
	}
	if err := m.pccResponder.CheckpointReady(); err != nil {
		return checkpointFailure(err)
	}
	if err := m.validateCheckpointCrossingKeys(); err != nil {
		return checkpointFailure(err)
	}
	if err := m.validateCheckpointIndirectKeys(); err != nil {
		return checkpointFailure(err)
	}
	if err := m.validateCheckpointRDMA(); err != nil {
		return checkpointFailure(err)
	}

	for i := range m.sfs {
		if child := m.sfs[i].model; child != nil {
			if err := child.CheckpointReady(); err != nil {
				return err
			}
		}
	}
	return nil
}

// Freeze is called after the native frontend gates callbacks. Its timers only
// signal that frontend; the firmware worker is joined by the native adapter.
func (m *Model) Freeze(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return checkpointFailure(err)
	}
	if err := m.CheckpointReady(); err != nil {
		return err
	}
	if err := m.freezeDPA(ctx); err != nil {
		return checkpointFailure(err)
	}
	m.freezeCheckpointClock(time.Now())
	m.stopCheckpointTimers()
	return nil
}
func (m *Model) stopCheckpointTimers() {
	if m.completionRetry != nil {
		m.completionRetry.Stop()
		m.completionRetry = nil
	}
	if m.wireRetry != nil {
		m.wireRetry.Stop()
		m.wireRetry = nil
	}
	if m.rdmaRetry != nil {
		m.rdmaRetry.Stop()
		m.rdmaRetry = nil
	}
	for i := range m.sfs {
		if child := m.sfs[i].model; child != nil {
			child.stopCheckpointTimers()
		}
	}
}

type modelCheckpoint struct {
	Controller                       *mpesw.ControllerCheckpoint
	NativeActive                     bool
	NativePeers                      []nativePeerCheckpoint
	CapturedAt                       time.Time
	Version                          int
	Graph                            checkpointGraph
	FirmwareStatus                   uint64
	Firmware, Burned                 *firmwareCheckpointIdentity
	QoS                              portqos.Port
	ForwardConfigured                bool
	ForwardGeneration, ForwardSerial uint64
}

// Atomics hold immutable values; serialize those values, never atomic internals.
type firmwareCheckpointIdentity struct {
	Major, Minor, Sub uint16
	Size              uint32
	PSID              string
}

func saveFirmwareIdentity(f *firmwareIdentity) *firmwareCheckpointIdentity {
	if f == nil {
		return nil
	}
	return &firmwareCheckpointIdentity{f.major, f.minor, f.sub, f.size, f.psid}
}
func (f *firmwareCheckpointIdentity) restore() *firmwareIdentity {
	if f == nil {
		return nil
	}
	return &firmwareIdentity{major: f.Major, minor: f.Minor, sub: f.Sub, size: f.Size, psid: f.PSID}
}
func (m *Model) Serialize() (json.RawMessage, error) { return m.serializeCheckpoint(false) }

// SerializeConfiguration retains device programming and completion ownership,
// but discards NIC-owned buffered network payloads without mutating the source.
func (m *Model) SerializeConfiguration() (json.RawMessage, error) { return m.serializeCheckpoint(true) }

// CapturedState owns reviewed plain data, independent of live execution.
// Its data contains no model, lock, worker, DMA capability or transport.
// Detaching it does not authorize resuming the machine before RAM capture ends.
type CapturedState struct {
	state modelCheckpoint
	data  map[int]checkpointdata.Value
}

func (m *Model) CaptureConfiguration(ctx context.Context) (*CapturedState, error) {
	return m.captureCheckpoint(ctx, true)
}

func (m *Model) serializeCheckpoint(configurationOnly bool) (json.RawMessage, error) {
	captured, err := m.captureCheckpoint(context.Background(), configurationOnly)
	if err != nil {
		return nil, err
	}
	return captured.Serialize()
}

func (m *Model) captureCheckpoint(ctx context.Context, configurationOnly bool) (*CapturedState, error) {
	if err := ctx.Err(); err != nil {
		return nil, checkpointFailure(err)
	}
	if m.checkpointDPA == nil {
		// Validate admission before acquiring the execution freeze gate.
		if err := m.Freeze(ctx); err != nil {
			return nil, err
		}
		defer m.Resume(context.WithoutCancel(ctx))
	}
	// Core pauses guest CPUs and gates this attachment before Freeze joins its worker.
	// Peer epochs, roots and forwarding counters here belong to this endpoint;
	// sibling messages update them through its gated event callback.
	capturedAt := m.checkpointFrozenAt
	if capturedAt.IsZero() {
		return nil, checkpointFailure(fmt.Errorf("capture requires a frozen clock"))
	}
	g := &checkpointEncoder{ids: map[any]int{}, now: capturedAt, configurationOnly: configurationOnly}
	root, err := saveModel(g, m)
	if err != nil {
		return nil, checkpointFailure(err)
	}
	state := modelCheckpoint{Version: 2, NativeActive: m.multiportState.Active(), NativePeers: m.nativePeerCheckpoint(), CapturedAt: capturedAt, Graph: checkpointGraph{Root: root, Nodes: g.nodes}, FirmwareStatus: m.firmwareStatus.Load(), Firmware: saveFirmwareIdentity(m.firmware.Load()), Burned: saveFirmwareIdentity(m.burnedFirmware.Load()), QoS: m.portQoS}
	if m.multiport != nil {
		v := m.multiport.Snapshot()
		state.Controller = &v
	}
	if m.multiportForward != nil {
		state.ForwardConfigured = true
		state.ForwardGeneration, state.ForwardSerial = m.multiportForward.generation, m.multiportForward.serial
	}
	return &CapturedState{state: state, data: g.data}, nil
}

// Serialize uses captured fields only. Live-device validation and resource
// lookups belong to admission/capture, never to this encoding phase.
func (c *CapturedState) Serialize() (json.RawMessage, error) {
	if c == nil {
		return nil, checkpointFailure(fmt.Errorf("missing captured state"))
	}
	state := c.state
	state.Graph.Nodes = append([]checkpointNode(nil), c.state.Graph.Nodes...)
	total := 0
	for id, value := range c.data {
		data, err := json.Marshal(value)
		if err != nil {
			return nil, checkpointFailure(err)
		}
		if err := recordCapturedNode(state.Graph.Nodes, &total, id, data); err != nil {
			return nil, checkpointFailure(err)
		}
	}
	data, err := json.Marshal(state)
	if err != nil {
		return nil, checkpointFailure(err)
	}
	if len(data) > checkpointjson.ExpandedLimit {
		return nil, checkpointFailure(fmt.Errorf("checkpoint component exceeds %d bytes: got %d", checkpointjson.ExpandedLimit, len(data)))
	}
	return data, nil
}

// The advertised bulk counter allocation alone contains 2^19 nodes.
const checkpointGraphNodeLimit = 1 << 20

func decodeCheckpointJSON(data []byte, dst any) error {
	return checkpointjson.DecodeBounded(data, dst, checkpointjson.ExpandedLimit)
}

func (m *Model) Deserialize(data json.RawMessage) error {
	commit, err := m.PrepareRestore(data)
	if err != nil {
		return err
	}
	commit()
	return nil
}

// PrepareRestore validates a detached graph before a composite checkpoint
// publishes any component. The returned commit cannot fail or perform I/O.
func (m *Model) PrepareRestore(data json.RawMessage) (func(), error) {
	if err := m.multiport.CheckpointReady(); err != nil {
		return nil, checkpointFailure(err)
	}
	if err := m.CheckpointReady(); err != nil {
		return nil, err
	}
	var state modelCheckpoint
	if err := decodeCheckpointJSON(data, &state); err != nil {
		return nil, checkpointFailure(err)
	}
	if state.ForwardConfigured != (m.multiportForward != nil) || (state.Controller != nil) != (m.multiport != nil) || state.Controller != nil && (state.Controller.Native && !state.Controller.Active || state.Controller.Vport && !state.Controller.Active) {
		return nil, checkpointFailure(fmt.Errorf("checkpoint multiport configuration differs"))
	}
	if state.FirmwareStatus&1 != 0 {
		return nil, checkpointFailure(fmt.Errorf("checkpoint requires a completed firmware reset"))
	}
	snapshot := state.Graph
	if state.Version != 2 || state.CapturedAt.IsZero() || snapshot.Root < 1 || snapshot.Root > len(snapshot.Nodes) || len(snapshot.Nodes) > checkpointGraphNodeLimit || snapshot.Nodes[snapshot.Root-1].Kind != "Model" {
		return nil, checkpointFailure(fmt.Errorf("invalid checkpoint version or root model"))
	}
	// References to the root retain the existing DMA domain. No selected live
	// field is replaced until the entire graph, topology and indexes validate.
	g := &checkpointDecoder{nodes: snapshot.Nodes, values: map[int]any{snapshot.Root: m}}
	var root checkpointModel
	if err := decodeCheckpointJSON(snapshot.Nodes[snapshot.Root-1].Data, &root); err != nil {
		return nil, checkpointFailure(err)
	}
	restored, err := decodeModel(g, root)
	if err != nil {
		return nil, checkpointFailure(err)
	}
	if restored.deviceGUID != m.deviceGUID || restored.nvSRIOV != m.nvSRIOV || restored.connectX9 != m.connectX9 || restored.vfCount != m.vfCount || restored.vfLimit != m.vfLimit || restored.hostVFMax != m.hostVFMax || restored.sfCount != m.sfCount || restored.sfLogSizeKiB != m.sfLogSizeKiB || restored.embedded != m.embedded || restored.plane != m.plane || restored.managedHost != m.managedHost || restored.eswitchManager != m.eswitchManager || restored.sfSupported != m.sfSupported || restored.function != m.function {
		return nil, checkpointFailure(fmt.Errorf("checkpoint function profile differs from configured attachment"))
	}
	if len(g.values) != len(snapshot.Nodes) {
		return nil, checkpointFailure(fmt.Errorf("checkpoint contains unreachable nodes"))
	}
	if restored.vfLimit > MaxVFs || restored.remoteVFCount > restored.hostVFMax {
		return nil, checkpointFailure(fmt.Errorf("invalid VF capacity"))
	}
	seen := map[*Model]bool{m: true}
	if err := validateCheckpointChildren(restored, seen); err != nil {
		return nil, checkpointFailure(err)
	}
	// Keep the destination configuration, including explicit defaults, across reset.
	if err := restored.restoreCheckpointLimits(m.resourceLimits); err != nil {
		return nil, checkpointFailure(err)
	}
	locked := map[*meterObject]bool{}
	for _, v := range g.values {
		if e, ok := v.(*flowEvaluation); ok {
			for meter := range e.meters {
				if meter == nil || locked[meter] {
					return nil, checkpointFailure(fmt.Errorf("invalid meter transaction ownership"))
				}
				locked[meter] = true
			}
		}
	}
	if err := restored.checkpointReady(m); err != nil {
		return nil, err
	}

	commitNativePeers, err := m.prepareNativePeers(restored, state.NativeActive, state.NativePeers)
	if err != nil {
		return nil, checkpointFailure(err)
	}
	// Reconstruct allocator and reverse indexes before publication. Graph model
	// references may point to the live root, so index only the detached candidate.
	if err := restored.rebuildCheckpointIndexes(); err != nil {
		return nil, checkpointFailure(err)
	}
	for _, v := range g.values {
		if child, ok := v.(*Model); ok && child != m {
			if !seen[child] {
				return nil, checkpointFailure(fmt.Errorf("checkpoint references a model outside the SF topology"))
			}
			if err := child.rebuildCheckpointIndexes(); err != nil {
				return nil, checkpointFailure(err)
			}
		}
	}
	for _, f := range []*firmwareCheckpointIdentity{state.Firmware, state.Burned} {
		if f != nil && (f.PSID == "" || len(f.PSID) > 16 || f.Size > 64<<20) {
			return nil, checkpointFailure(fmt.Errorf("invalid firmware identity"))
		}
	}
	if (restored.multiportForward != nil) != (m.multiportForward != nil) {
		return nil, checkpointFailure(fmt.Errorf("checkpoint forwarding graph differs"))
	}
	if restored.multiportForward != nil {
		f := restored.multiportForward
		if f.plane != m.plane || f.enabled && (f.session[0] == 0 || f.session[1] == 0) {
			return nil, checkpointFailure(fmt.Errorf("invalid checkpoint forwarding session"))
		}
		f.link = m.multiportForward.link
	}
	if err := restored.bindCheckpointDPA(m); err != nil {
		return nil, checkpointFailure(err)
	}
	for i := range restored.sfs {
		if child := restored.sfs[i].model; child != nil {
			if err := child.bindCheckpointDPA(child); err != nil {
				return nil, checkpointFailure(err)
			}
		}
	}
	// The detached candidate is unpublished, so acquiring its leases cannot wait
	// for guest work. The commit transfers their ownership to the live models.
	if err := restored.freezeDPA(context.Background()); err != nil {
		return nil, checkpointFailure(err)
	}
	return func() {
		m.resumeDPA()
		m.releaseIntrospectionCopy()
		m.hostCopyCursor = 0
		applyCheckpointModel(m, restored)
		m.checkpointDPA = restored.checkpointDPA
		m.checkpointFrozenAt = time.Time{}
		m.freezeCheckpointClock(state.CapturedAt)
		if state.Controller != nil {
			m.multiport.RestoreCheckpoint(*state.Controller)
		}
		commitNativePeers()
		m.portQoS = state.QoS
		if m.multiportForward != nil {
			m.multiportForward.generation, m.multiportForward.serial = state.ForwardGeneration, state.ForwardSerial
		}
		m.firmwareStatus.Store(state.FirmwareStatus)
		m.firmware.Store(state.Firmware.restore())
		m.burnedFirmware.Store(state.Burned.restore())
		m.hwsArguments = restored.hwsArguments
		m.activeRQT, m.activeSTCUsage = restored.activeRQT, restored.activeSTCUsage
		m.packetDMA = new(packetDMAScratch)
		m.wireSchedule.Reset() // In-flight transport timing is not guest programming.
		m.rebindCheckpointChildren()
		for meter := range locked {
			meter.mu.Lock()
		}
	}, nil
}

func validateCheckpointChildren(m *Model, seen map[*Model]bool) error {
	for i := range m.sfs {
		sf := &m.sfs[i]
		if sf.Value > sfTeardown {
			return fmt.Errorf("invalid SF state at slot %d", i)
		}
		if child := sf.model; child != nil {
			if seen[child] || child.function != SFBaseID+uint16(i) || sf.Value == sfInvalid || child.sfSupported || !maps.Equal(child.resourceLimits, m.resourceLimits) || child.connectX9 != m.connectX9 || child.plane != m.plane || child.deviceGUID != m.deviceGUID {
				return fmt.Errorf("invalid SF topology at slot %d", i)
			}
			seen[child] = true
			for j := range child.sfs {
				if child.sfs[j].model != nil {
					return fmt.Errorf("nested SF model at slot %d", i)
				}
			}
		} else if sf.Value != sfInvalid {
			return fmt.Errorf("missing SF model at slot %d", i)
		}
	}
	return nil
}

func (m *Model) rebindCheckpointChildren() {
	for number := range m.vfVports {
		if view := m.vfVports[number]; view != nil && m.checkpointVFLink != nil {
			view.link = m.checkpointVFLink(uint16(number))
		}
	}
	for i := range m.sfs {
		sf := &m.sfs[i]
		if child := sf.model; child != nil {
			child.parent, child.sf = m, sf
			child.connectX9 = m.connectX9
			child.memory, child.notifier = m.memory, m.notifier
			child.dpaLibraries = m.dpaLibraries
			child.SetStatistics(m.statistics)
			child.CaptureAttachment, child.Trace = m.CaptureAttachment, m.Trace
			child.ResourceTrace, child.ResourceTraceAll = m.ResourceTrace, m.ResourceTraceAll
			child.link = &sfPacketLink{parent: m, function: child.function}
		}
		// The fresh frontend observer was initialized against empty SF slots.
		// Republish saved command/revision windows after rebinding each child.
		m.publishSFInitSegment(i)
	}
}

func (m *Model) rebuildCheckpointIndexes() error {
	if err := m.validateCheckpointCrossingKeys(); err != nil {
		return checkpointFailure(err)
	}
	if err := m.validateCheckpointIndirectKeys(); err != nil {
		return err
	}
	if err := m.validateCheckpointRDMA(); err != nil {
		return err
	}
	m.activeRQT, m.activeSTCUsage = nil, nil
	m.hwsArguments.Reset()
	seen := map[*hwsEntry]bool{}
	for key, leaf := range m.hwsLeaves {
		if leaf == nil {
			return fmt.Errorf("nil steering allocation")
		}
		if key.kind == hwsARG {
			if err := m.hwsArguments.RestoreWithin(key.id, leaf.count, m.resourceLimit("max_header_modify_arguments", hwsARGSlots)); err != nil {
				return err
			}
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
	return nil
}

func (m *Model) Resume(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return checkpointFailure(err)
	}
	m.resumeCheckpointClock(time.Now())
	m.resumeDPA()
	if m.notifier != nil {
		m.notifier.Notify()
	}
	return nil
}

// RebindCheckpointVFLinks installs process-local transport capabilities for
// restored manager observations without changing the saved VF policy.
func (m *Model) RebindCheckpointVFLinks(link func(uint16) PacketLink) {
	m.checkpointVFLink = link
	for number, view := range m.vfVports {
		if view != nil {
			view.link = link(uint16(number))
		}
	}
}

// RunningFirmwareLoaded reports whether resume should preserve a latched image.
func (m *Model) RunningFirmwareLoaded() bool { return m.firmwareIdentity() != nil }
