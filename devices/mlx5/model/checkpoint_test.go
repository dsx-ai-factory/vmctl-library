// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/json"
	"github.com/NVIDIA/vmctl/pkg/device"
	"testing"
)

func TestCheckpointPreservesHWSForwardingAndDeletion(t *testing.T) {
	m, mem, _, sqn, rtc, table := gtaFixture(t)
	frame := ethernetFrame()
	postGTA(t, m, mem, sqn, gtaWQE(sqn, rtc, 0, false, frame))
	gtaRoot(t, m, table)
	if err := m.Freeze(t.Context()); err != nil {
		t.Fatal(err)
	}
	data, err := m.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	restored, err := New(mem)
	if err != nil {
		t.Fatal(err)
	}
	link := &testLink{}
	restored.SetPacketLink(link)
	if err := restored.Deserialize(data); err != nil {
		t.Fatal(err)
	}
	if restored.memory != mem || restored.link != link {
		t.Fatal("runtime capabilities replaced")
	}
	if err := restored.Resume(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := restored.forwardSwitch(switchPacket{source: 0, frame: frame}); err != nil {
		t.Fatal(err)
	}
	if len(link.tx) != 1 || !bytes.Equal(link.tx[0], frame) {
		t.Fatal("restored steering rule did not forward")
	}
	// Deletion exercises shared STC/RTC references and reconstructed usage indexes.
	postGTA(t, restored, mem, sqn, gtaWQE(sqn, rtc, 2, true, frame))
	if _, err := restored.forwardSwitch(switchPacket{source: 0, frame: frame}); err != nil {
		t.Fatal(err)
	}
	if len(link.tx) != 1 {
		t.Fatal("deleted restored rule still forwarded")
	}
}

func TestCheckpointMalformedReferenceDoesNotReplaceLiveModel(t *testing.T) {
	m, _ := newTestModel(t)
	data, err := m.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	var graph checkpointGraph
	if err := json.Unmarshal(data, &graph); err != nil {
		t.Fatal(err)
	}
	var root checkpointModel
	if err := json.Unmarshal(graph.Nodes[graph.Root-1].Data, &root); err != nil {
		t.Fatal(err)
	}
	root.Eqs = []struct {
		Key   byte
		Value int
	}{{7, 999999}}
	graph.Nodes[graph.Root-1].Data, err = json.Marshal(root)
	if err != nil {
		t.Fatal(err)
	}
	data, err = json.Marshal(graph)
	if err != nil {
		t.Fatal(err)
	}
	m.queue = 1234
	if err := m.Deserialize(data); err == nil {
		t.Fatal("accepted invalid graph")
	}
	if m.queue != 1234 {
		t.Fatal("failed load changed live model")
	}
}

func TestCheckpointPreservesSRIOVAndRemoteVportPolicy(t *testing.T) {
	pf, memory := newTestModel(t)
	if err := pf.DeclareVFs(16); err != nil {
		t.Fatal(err)
	}
	pf.initialized = true
	pf.vfEnabled[0], pf.vfEnabled[7] = true, true
	pf.ConfigureHostFunctions(nil, false, true, 16, [6]byte{2, 0, 0, 0, 0, 1})
	pf.hostFunctions.count, pf.hostFunctions.desired = 8, 8
	pf.hostFunctions.policy[8] = 3
	pf.hostFunctions.ports[8].portWasUp = true
	vf, err := pf.NewVF(7, memory)
	if err != nil {
		t.Fatal(err)
	}
	vf.queue, vf.initialized = 0x1234000, true
	if err := pf.Freeze(t.Context()); err != nil {
		t.Fatal(err)
	}
	pfData, err := pf.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	if err := vf.Freeze(t.Context()); err != nil {
		t.Fatal(err)
	}
	vfData, err := vf.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	restored, freshMemory := newTestModel(t)
	if err := restored.Deserialize(pfData); err != nil {
		t.Fatal(err)
	}
	if restored.vfLimit != 16 || !restored.vfEnabled[7] || restored.vfEnabled[6] || restored.hostFunctions.policy[8] != 3 || restored.hostFunctions.count != 8 || !restored.hostFunctions.ports[8].portWasUp {
		t.Fatal("lost VF enablement or remote policy")
	}
	restoredVF, err := restored.NewVF(7, freshMemory)
	if err != nil {
		t.Fatal(err)
	}
	if err := restoredVF.Deserialize(vfData); err != nil {
		t.Fatal(err)
	}
	if restoredVF.parent != restored || restoredVF.memory != freshMemory || restoredVF.queue != 0x1234000 || !restoredVF.initialized {
		t.Fatal("VF state or DMA binding lost")
	}
}

func TestCheckpointPreservesSubfunctionStateAndRuntimeBindings(t *testing.T) {
	m, memory := newTestModel(t)
	if err := m.DeclareSFs(); err != nil {
		t.Fatal(err)
	}
	child, err := New(memory)
	if err != nil {
		t.Fatal(err)
	}
	child.function, child.queue = SFBaseID+2, 0x6789000
	m.sfs[2] = subfunction{model: child, state: sfActive, armed: true, changed: true, number: 21}
	child.parent, child.sf = m, &m.sfs[2]
	if err := m.Freeze(t.Context()); err != nil {
		t.Fatal(err)
	}
	data, err := m.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	restored, freshMemory := newTestModel(t)
	if err := restored.Deserialize(data); err != nil {
		t.Fatal(err)
	}
	sf := &restored.sfs[2]
	if sf.state != sfActive || sf.number != 21 || !sf.armed || !sf.changed || sf.model.queue != 0x6789000 {
		t.Fatal("lost SF configuration")
	}
	if sf.model.parent != restored || sf.model.sf != sf || sf.model.memory != freshMemory || sf.model.link == nil {
		t.Fatal("SF runtime bindings were not reconstructed")
	}
}

func TestCheckpointReconnectPreservesRemoteVFTopology(t *testing.T) {
	_, original, _, _ := hostFunctionPair(t)
	original.hostFunctions.count, original.hostFunctions.reported, original.hostFunctions.desired = 2, 2, 2
	original.hostFunctions.ports[1].enabled = true
	if err := original.Freeze(t.Context()); err != nil {
		t.Fatal(err)
	}
	data, err := original.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	_, restored, hp, dp := hostFunctionPair(t)
	dp.connected = false
	if err := restored.Deserialize(data); err != nil {
		t.Fatal(err)
	}
	for _, connected := range []bool{false, true} {
		dp.connected = connected
		if err := restored.handleHostFunctions(); err != nil {
			t.Fatal(err)
		}
		h := restored.hostFunctions
		if h.count != 2 || h.reported != 2 || h.barrier || !h.ports[1].enabled {
			t.Fatal("transport reconnection withdrew restored VF topology")
		}
	}
	frame := hostFrame(1)
	frame[9] = 2
	dp.rx = append(dp.rx, device.Message{From: hp.id, Data: frame})
	if err := restored.handleHostFunctions(); err != nil {
		t.Fatal(err)
	}
	if restored.hostFunctions.restorePending || restored.hostFunctions.barrier {
		t.Fatal("matching host state did not finish restore")
	}
	// Once reconciled, a real later disconnect retains normal removal semantics.
	dp.connected = false
	if err := restored.handleHostFunctions(); err != nil {
		t.Fatal(err)
	}
	if restored.hostFunctions.count != 0 || restored.hostFunctions.ports[1].enabled {
		t.Fatal("ordinary disconnect stopped withdrawing VFs")
	}
}
