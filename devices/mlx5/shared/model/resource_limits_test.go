// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package model

import (
	"encoding/binary"
	"encoding/json"
	"maps"
	"strconv"
	"strings"
	"testing"
)

func TestResourceLimitsMaximumCapabilitiesFitWireFields(t *testing.T) {
	m, _ := newTestModel(t)
	values := make(map[string]string)
	for _, spec := range resourceLimitSpecs {
		values[spec.name] = strconv.FormatUint(uint64(spec.maximum), 10)
	}
	configureTestResourceLimits(t, m, values)
	caps := m.maximumCaps()
	for field, want := range map[string]uint64{
		"max_qp_cnt": 128, "log_max_cq": 20, "log_max_qp": 20,
		"log_max_uctx": 15, "log_max_pd": 20, "log_max_mkey": 20,
		"log_max_cq_sz": 15, "log_max_rqt_size": 12,
		"max_flow_counter_15_0": 0, "max_flow_counter_31_16": 128,
		"log_max_num_header_modify_argument": 24,
	} {
		if got := get(caps[:], "cmd_hca_cap", field); got != want {
			t.Errorf("%s=%d, want %d", field, got, want)
		}
	}
	out := make([]byte, 4112)
	m.queryExtendedCaps(0x1b, make([]byte, 16), out)
	for field, want := range map[string]uint64{
		"log_max_num_stc": 20, "log_max_num_ste": 24,
		"log_max_num_rtc": 20, "log_max_num_header_modify_pattern": 20,
		"stc_alloc_log_max": 16, "ste_alloc_log_max": 20,
	} {
		if got := get(out[16:], "wqe_based_flow_table_cap", field); got != want {
			t.Errorf("%s=%d, want %d", field, got, want)
		}
	}
}

func configureTestResourceLimits(t *testing.T, m *Model, values map[string]string) {
	t.Helper()
	if err := m.ConfigureResourceLimits(func(name string) (string, bool) { v, ok := values[name]; return v, ok }); err != nil {
		t.Fatal(err)
	}
}

func TestResourceLimitValidationIsAtomic(t *testing.T) {
	m, _ := newTestModel(t)
	configureTestResourceLimits(t, m, map[string]string{"max_stc": "32"})
	for _, value := range []string{"", "0", "3", "-1", "4294967296", "2097152"} {
		err := m.ConfigureResourceLimits(func(name string) (string, bool) { return value, name == "max_stc" })
		if err == nil || !strings.Contains(err.Error(), "max_stc") {
			t.Fatalf("value %q: expected parameter diagnostic, got %v", value, err)
		}
		if m.resourceLimit("max_stc", 0) != 32 {
			t.Fatal("invalid configuration changed capacity")
		}
	}
	if err := m.ConfigureResourceLimits(func(name string) (string, bool) {
		values := map[string]string{"max_mkeys": "8", "max_free_mkeys": "16"}
		v, ok := values[name]
		return v, ok
	}); err == nil {
		t.Fatal("accepted free-key capacity above total")
	}
	m.enabled = true
	if err := m.ConfigureResourceLimits(func(string) (string, bool) { return "", false }); err == nil {
		t.Fatal("changed capacity while device was running")
	}
}

func TestResourceLimitsSteeringAdmissionAndReclamation(t *testing.T) {
	m, _ := newTestModel(t)
	configureTestResourceLimits(t, m, map[string]string{"max_stc": "8", "max_stc_alloc": "2"})
	m.enabled, m.initialized = true, true
	uid := steeringUID(t, m)
	caps := make([]byte, 4112)
	m.queryExtendedCaps(0x1b, make([]byte, 16), caps)
	if get(caps[16:], "wqe_based_flow_table_cap", "log_max_num_stc") != 3 || get(caps[16:], "wqe_based_flow_table_cap", "stc_alloc_log_max") != 1 {
		t.Fatal("capabilities differ from configured pool/allocation sizes")
	}
	in := hwsRequest(uid, hwsSTC, 0, 144)
	in[12] = 2
	ownerStatus(t, m, 0xa00, in, 16, 3)
	in[12] = 1
	for cycle := 0; cycle < 3; cycle++ {
		var ids []uint32
		for i := 0; i < 4; i++ {
			out := ownerStatus(t, m, 0xa00, in, 16, 0)
			ids = append(ids, binary.BigEndian.Uint32(out[8:12]))
		}
		ownerStatus(t, m, 0xa00, in, 16, 0xf)
		for _, id := range ids {
			ownerStatus(t, m, 0xa03, hwsRequest(uid, hwsSTC, id, 16), 16, 0)
		}
		if len(m.retiredSlots) != 0 || len(m.hwsLeaves) != 0 {
			t.Fatal("retry cleanup leaked steering slots")
		}
	}
}

func TestResourceLimitsCounterAndDomainAdmission(t *testing.T) {
	m, _ := newTestModel(t)
	configureTestResourceLimits(t, m, map[string]string{"max_flow_counters": "128", "max_pd": "2", "max_mkeys": "8"})
	m.enabled, m.initialized = true, true
	uid := steeringUID(t, m)
	in := steeringRequest(uid, 16)
	ownerStatus(t, m, 0x800, in, 16, 0)
	ownerStatus(t, m, 0x800, in, 16, 0xf)
	in[15] = 1
	out := ownerStatus(t, m, 0x939, in, 16, 0)
	ownerStatus(t, m, 0x939, in, 16, 0xf)
	clear(in[8:])
	copy(in[8:12], out[8:12])
	ownerStatus(t, m, 0x93a, in, 16, 0)
	clear(in[8:])
	in[15] = 1
	ownerStatus(t, m, 0x939, in, 16, 0)
	if b := m.mkeyBudget(); b.Total != 8 || b.Free != 8 {
		t.Fatalf("key budget: %+v", b)
	}
	caps := m.maximumCaps()
	if get(caps[:], "cmd_hca_cap", "max_flow_counter_15_0") != 128 || get(caps[:], "cmd_hca_cap", "log_max_pd") != 1 || get(caps[:], "cmd_hca_cap", "log_max_mkey") != 3 {
		t.Fatal("configured counters/domain/key capacities not advertised")
	}
}

func TestResourceLimitsCheckpointAndReset(t *testing.T) {
	m, mem := newTestModel(t)
	values := map[string]string{"max_stc": "32", "max_header_modify_arguments": "64"}
	configureTestResourceLimits(t, m, values)
	m.Reset()
	if m.resourceLimit("max_stc", 0) != 32 {
		t.Fatal("reset discarded configured limits")
	}
	m.enabled, m.initialized = true, true
	uid := steeringUID(t, m)
	in := hwsRequest(uid, hwsSTC, 0, 144)
	in[12] = 4
	ownerStatus(t, m, 0xa00, in, 16, 0)
	data, err := m.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	restored := checkpointTarget(t, m, mem)
	if err := restored.Deserialize(data); err == nil {
		t.Fatal("restored into different resource geometry")
	}
	configureTestResourceLimits(t, restored, values)
	if err := restored.Deserialize(data); err != nil {
		t.Fatal(err)
	}
	if !maps.Equal(restored.resourceLimits, m.resourceLimits) || len(restored.hwsLeaves) != 16 {
		t.Fatal("checkpoint lost capacity or allocations")
	}
	ownerStatus(t, restored, 0xa00, in, 16, 0)
	ownerStatus(t, restored, 0xa00, in, 16, 0xf)
}

func TestResourceLimitsSFInheritance(t *testing.T) {
	m, _ := newTestModel(t)
	configureTestResourceLimits(t, m, map[string]string{"max_stc": "32", "max_cq": "16"})
	m.ConfigureFunction(true, true, 9, nil)
	m.ConfigureESwitchManager(true)
	if err := m.DeclareSFs(); err != nil {
		t.Fatal(err)
	}
	m.enabled, m.initialized = true, true
	ownerStatus(t, m, opAllocSF, sfRequest(SFBaseID, 16), 16, 0)
	child := m.sfs[0].model
	if child == nil || !maps.Equal(child.resourceLimits, m.resourceLimits) || child.objectLimit(0x400) != 16 {
		t.Fatal("SF did not inherit configured limits")
	}
	child.Reset()
	if child.steeringCapacity(hwsSTC) != 32 {
		t.Fatal("SF reset discarded configured limits")
	}
}

func TestResourceLimitsArgumentsAdmissionAndCheckpoint(t *testing.T) {
	m, mem := newTestModel(t)
	values := map[string]string{"max_header_modify_arguments": "8"}
	configureTestResourceLimits(t, m, values)
	m.enabled, m.initialized = true, true
	uid := steeringUID(t, m)
	pd := ownerStatus(t, m, 0x800, steeringRequest(uid, 16), 16, 0)
	in := hwsRequest(uid, hwsARG, 0, 36)
	copy(in[32:], pd[8:12])
	in[12] = 2
	first := ownerStatus(t, m, 0xa00, in, 16, 0)
	ownerStatus(t, m, 0xa00, in, 16, 0)
	ownerStatus(t, m, 0xa00, in, 16, 0xf)
	data, err := m.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	restored := checkpointTarget(t, m, mem)
	configureTestResourceLimits(t, restored, values)
	if err := restored.Deserialize(data); err != nil {
		t.Fatal(err)
	}
	ownerStatus(t, restored, 0xa00, in, 16, 0xf)
	id := binary.BigEndian.Uint32(first[8:12])
	ownerStatus(t, restored, 0xa03, hwsRequest(uid, hwsARG, id, 16), 16, 0)
	out := ownerStatus(t, restored, 0xa00, in, 16, 0)
	if binary.BigEndian.Uint32(out[8:12]) != id {
		t.Fatal("restored ARG allocation was not reclaimed")
	}
}

func TestResourceLimitWireBoundaries(t *testing.T) {
	m, _ := newTestModel(t)
	for _, tc := range []struct{ name, value, expected string }{
		{"max_q_counters", "256", "a decimal power of two from 1 through 128"},
		{"max_q_counters", "512", "a decimal power of two from 1 through 128"},
		{"max_eq_size", "1", "a decimal power of two from 2 through 32768"},
	} {
		err := m.ConfigureResourceLimits(func(name string) (string, bool) { return tc.value, name == tc.name })
		want := "invalid mlx5 resource limit\n  parameter: " + tc.name + "\n  value: " + tc.value + "\n  expected: " + tc.expected
		if err == nil || err.Error() != want {
			t.Errorf("%s=%s: got %v, want %s", tc.name, tc.value, err, want)
		}
	}
	configureTestResourceLimits(t, m, map[string]string{"max_eq_size": "2", "max_q_counters": "128"})
	caps := m.maximumCaps()
	if got := get(caps[:], "cmd_hca_cap", "log_max_eq_sz"); got != 1 {
		t.Fatalf("log_max_eq_sz=%d, want 1", got)
	}
	m.initialized = true
	for id := 1; id <= 128; id++ {
		out := make([]byte, 16)
		if err := m.qCounterCommand(opAllocQCounter, make([]byte, 16), out); err != nil {
			t.Fatal(err)
		}
		if out[0] != 0 || int(out[11]) != id {
			t.Fatalf("allocation %d returned status %d, ID %d", id, out[0], out[11])
		}
	}
	out := make([]byte, 16)
	if err := m.qCounterCommand(opAllocQCounter, make([]byte, 16), out); err != nil {
		t.Fatal(err)
	}
	if out[0] != 0xf {
		t.Fatalf("exhausted Q-counter pool returned status %d", out[0])
	}
}

func TestHistoricalCheckpointWithExplicitDefaultLimits(t *testing.T) {
	source, mem := newTestModel(t)
	data, err := source.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	var state modelCheckpoint
	if err := json.Unmarshal(data, &state); err != nil {
		t.Fatal(err)
	}
	node := &state.Graph.Nodes[state.Graph.Root-1]
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(node.Data, &fields); err != nil {
		t.Fatal(err)
	}
	delete(fields, "resourceLimits")
	node.Data, err = json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	data, err = json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	target := checkpointTarget(t, source, mem)
	configureTestResourceLimits(t, target, map[string]string{"max_stc": "8192", "max_q_counters": "64", "max_eq": "228"})
	if err := target.Deserialize(data); err != nil {
		t.Fatal(err)
	}
	if target.resourceLimits["max_eq"] != 228 {
		t.Fatal("restore discarded destination configuration")
	}
	mismatch := checkpointTarget(t, source, mem)
	configureTestResourceLimits(t, mismatch, map[string]string{"max_q_counters": "32"})
	if err := mismatch.Deserialize(data); err == nil {
		t.Fatal("accepted different effective limit")
	}
}

func TestCheckpointConfiguredQPCount(t *testing.T) {
	m, _ := newTestModel(t)
	configureTestResourceLimits(t, m, map[string]string{"max_qp": "128"})
	m.rdmaQPs = make(map[uint32]*rdmaQP)
	for id := uint32(1); id <= 128; id++ {
		m.rdmaQPs[id] = &rdmaQP{}
	}
	if err := m.validateCheckpointRDMA(); err != nil {
		t.Fatal(err)
	}
	m.rdmaQPs[129] = &rdmaQP{}
	if err := m.validateCheckpointRDMA(); err == nil {
		t.Fatal("accepted 129 queues with max_qp=128")
	}
}

func TestCheckpointClampedSteeringAllocation(t *testing.T) {
	for _, pool := range []string{"max_stc", "max_ste"} {
		t.Run(pool, func(t *testing.T) {
			m, _ := newTestModel(t)
			configureTestResourceLimits(t, m, map[string]string{pool: "32"})
			if err := m.restoreCheckpointLimits(map[string]uint32{pool: 32, pool + "_alloc": 32}); err != nil {
				t.Fatal(err)
			}
			if err := m.restoreCheckpointLimits(map[string]uint32{pool: 32, pool + "_alloc": 16}); err == nil {
				t.Fatal("accepted a different allocation limit")
			}
		})
	}
}
