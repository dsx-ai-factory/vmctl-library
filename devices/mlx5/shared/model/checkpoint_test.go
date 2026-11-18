// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/json"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/pcc"
	sfstate "github.com/NVIDIA/vmctl/devices/mlx5/shared/subfunction"
	"github.com/NVIDIA/vmctl/pkg/device"
	"testing"
	"time"
)

func TestConnectX9CheckpointContract(t *testing.T) {
	m, err := NewConnectX9(&memory{data: make([]byte, 1<<20)})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := any(m).(device.Checkpointer); !ok {
		t.Fatal("ConnectX-9 model does not implement the execution checkpoint contract")
	}
}

func checkpointTarget(t *testing.T, source *Model, mem *memory) *Model {
	t.Helper()
	m, err := newModel(mem, source.connectX9)
	if err != nil {
		t.Fatal(err)
	}
	m.ConfigureFunction(source.embedded, !source.embedded && source.managedHost || source.embedded, source.deviceGUID, nil)
	if err := m.ConfigurePlane(source.plane); err != nil {
		t.Fatal(err)
	}
	m.ConfigureESwitchManager(source.eswitchManager)
	m.function = source.function
	m.sfCount, m.sfLogSizeKiB = source.sfCount, source.sfLogSizeKiB
	m.sfSupported = source.sfSupported
	m.hostVFMax, m.vfCount, m.vfLimit = source.hostVFMax, source.vfCount, source.vfLimit
	return m
}

func TestCheckpointHWSForwardingAndDeletion(t *testing.T) {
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
	restored := checkpointTarget(t, m, mem)
	link := &testLink{}
	restored.RebindManagedLinks(&testLink{}, link)
	if err := restored.Deserialize(data); err != nil {
		t.Fatal(err)
	}
	if restored.memory != mem || restored.managedUplink != link {
		t.Fatal("restored over runtime capabilities")
	}
	if err := restored.Resume(t.Context()); err != nil {
		t.Fatal(err)
	}
	restored.forwardManaged(hostVport, 0, frame)
	if len(link.tx) != 1 || !bytes.Equal(link.tx[0], frame) {
		t.Fatal("saved HWS rule did not forward", len(link.tx))
	}
	postGTA(t, restored, mem, sqn, gtaWQE(sqn, rtc, 2, true, frame))
	restored.forwardManaged(hostVport, 0, frame)
	if len(link.tx) != 1 {
		t.Fatal("deleted restored HWS rule still forwarded")
	}
}

func TestCheckpointSFQueueIdentityAndFirmware(t *testing.T) {
	m, mem := newTestModel(t)
	m.ConfigureFunction(true, true, 9, nil)
	m.ConfigureESwitchManager(true)
	if err := m.DeclareSFs(); err != nil {
		t.Fatal(err)
	}
	child, err := newModel(mem, m.connectX9)
	if err != nil {
		t.Fatal(err)
	}
	child.function, child.queue = SFBaseID+2, 0x6789000
	child.connectX9 = m.connectX9
	child.deviceGUID = m.deviceGUID
	m.sfs[2] = subfunction{State: sfstate.State{Value: sfActive, Armed: true, Changed: true, Number: 21}, model: child}
	child.parent, child.sf = m, &m.sfs[2]
	cq := &completionQueue{producer: 17, armed: true}
	sq := &nicObject{context: make([]byte, 256), consumer: 11, pending: [][]byte{{1, 2, 3}}, sent: 0}
	child.cqs[7] = cq
	child.objects[resourceKey{0x904, 8}] = sq
	work := packetWork{model: child, sq: sq, cq: cq, id: 8}
	m.ready = []packetWork{work}
	m.queued = map[packetWork]bool{work: true}
	if err := m.LoadFirmware("82.48.1886", "MT_0000001774", 0); err != nil {
		t.Fatal(err)
	}
	if err := m.LoadBurnedFirmware("82.49.1887", "MT_0000001774", 67108864); err != nil {
		t.Fatal(err)
	}
	m.portQoS.Trust = 2
	data, err := m.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	freshMem := &memory{data: make([]byte, 1<<20)}
	restored := checkpointTarget(t, m, freshMem)
	if err := restored.Deserialize(data); err != nil {
		t.Fatal(err)
	}
	sf := &restored.sfs[2]
	if sf.Value != sfActive || !sf.Armed || !sf.Changed || sf.Number != 21 || sf.model.queue != 0x6789000 {
		t.Fatal("lost SF registers")
	}
	if sf.model.parent != restored || sf.model.sf != sf || sf.model.memory != freshMem || sf.model.link == nil {
		t.Fatal("SF capabilities not rebound")
	}
	if restored.ready[0].model != sf.model || restored.ready[0].sq != sf.model.objects[resourceKey{0x904, 8}] || restored.ready[0].cq != sf.model.cqs[7] || !restored.queued[restored.ready[0]] {
		t.Fatal("queue graph identity lost")
	}
	if restored.firmwareIdentity().sub != 1886 || restored.burnedFirmwareIdentity().sub != 1887 || restored.portQoS.Trust != 2 {
		t.Fatal("firmware running/burned latch or QoS lost")
	}
}

func TestCheckpointRejectsMalformedGraphAtomically(t *testing.T) {
	m, mem := newTestModel(t)
	data, err := m.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	var state modelCheckpoint
	if err := json.Unmarshal(data, &state); err != nil {
		t.Fatal(err)
	}
	var root checkpointModel
	if err := json.Unmarshal(state.Graph.Nodes[state.Graph.Root-1].Data, &root); err != nil {
		t.Fatal(err)
	}
	root.Eqs = []struct {
		Key   byte
		Value int
	}{{7, 999999}}
	state.Graph.Nodes[state.Graph.Root-1].Data, err = json.Marshal(root)
	if err != nil {
		t.Fatal(err)
	}
	corrupt, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	restored := checkpointTarget(t, m, mem)
	restored.queue = 1234
	if err := restored.Deserialize(corrupt); err == nil {
		t.Fatal("accepted missing event queue reference")
	}
	if restored.queue != 1234 {
		t.Fatal("failed restore replaced live model")
	}
	state.Graph.Nodes = append(state.Graph.Nodes, checkpointNode{Kind: "Model", Data: json.RawMessage(`{}`)})
	corrupt, err = json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	if err := restored.Deserialize(corrupt); err == nil {
		t.Fatal("accepted unreachable model")
	}
}

func TestCheckpointUnsupportedExecutionIsExplicit(t *testing.T) {
	cases := []struct {
		name, detail string
		prepare      func(*Model)
	}{
		{"preboot", "checkpoint requires Ethernet runtime mode", func(m *Model) { m.preboot.Active = true }},
		{"rdma DPA", "checkpoint does not support DPA/PCC queue 1", func(m *Model) { m.rdmaQPs[1] = &rdmaQP{dpaOwner: 1} }},
		{"dpa", "checkpoint does not support allocated DPA or PCC resources", func(m *Model) { m.dpaProcessIDs = map[uint32]dpa.Handle{1: 1} }},
		{"pcc responder", "checkpoint does not support allocated DPA or PCC resources", func(m *Model) {
			var err error
			m.pccResponder, err = pcc.NewResponder(256, time.Second)
			if err != nil {
				t.Fatal(err)
			}
		}},
		{"pending command", "checkpoint requires completed firmware commands", func(m *Model) { m.pendingCommand = &pendingCommand{} }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m, _ := newTestModel(t)
			tc.prepare(m)
			err := m.Freeze(t.Context())
			want := "mlx5 checkpoint state is invalid\n  system error: " + tc.detail
			if err == nil || err.Error() != want {
				t.Fatalf("got %v; want %s", err, want)
			}
			if _, err := m.Serialize(); err == nil {
				t.Fatal("unsupported execution serialized")
			}
		})
	}
}
