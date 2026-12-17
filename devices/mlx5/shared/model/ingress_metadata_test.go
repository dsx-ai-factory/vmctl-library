// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"os"
	"strings"
	"testing"
)

func metadataRequest(value uint32) []byte {
	in := make([]byte, 24)
	in[12], in[15] = 3, 1
	binary.BigEndian.PutUint32(in[16:], 0x10511010)
	binary.BigEndian.PutUint32(in[20:], value)
	return in
}
func ingressTable(t *testing.T, m *Model, port uint16) (uint32, uint32) {
	t.Helper()
	selectPort := func(in []byte) { in[8] = 0x80; binary.BigEndian.PutUint16(in[10:], port); in[16] = 3 }
	in := make([]byte, 64)
	selectPort(in)
	set(in[24:], "flow_table_context", "log_size", 3)
	table := mustCommand(t, m, 0x930, in)
	in = make([]byte, 1024)
	selectPort(in)
	binary.BigEndian.PutUint32(in[20:], table)
	binary.BigEndian.PutUint32(in[36:], 7)
	group := mustCommand(t, m, 0x933, in)
	in = make([]byte, 64)
	selectPort(in)
	binary.BigEndian.PutUint32(in[20:], table)
	mustCommand(t, m, 0x92f, in)
	return table, group
}
func ingressRule(table, group uint32, port uint16, action uint64, header uint32) []byte {
	in := managedRule(table, group, 0, 3, 0, 0, action, 0, 0)
	in[8] = 0x80
	binary.BigEndian.PutUint16(in[10:], port)
	set(in[64:], "flow_context", "modify_header_id", uint64(header))
	return in
}
func TestIngressC0SteeringIsolationAndDrop(t *testing.T) {
	m, _, host, wire := managedFixture(t)
	header := mustCommand(t, m, 0x940, metadataRequest(0x1234))
	acl, group := ingressTable(t, m, hostVport)
	rule := ingressRule(acl, group, hostVport, 1|0x40, header)
	mustCommand(t, m, 0x936, rule)
	frame := ethernetFrame()
	match, ok, err := m.ingressMatch(hostVport, 0, frame)
	if !ok || err != nil || binary.BigEndian.Uint32(match[236:]) != 0x12340000 {
		t.Fatal("host ACL did not tag C0")
	}
	other, ok, err := m.ingressMatch(uplinkVport, 0, frame)
	if !ok || err != nil || binary.BigEndian.Uint32(other[236:]) != 0 {
		t.Fatal("cross-vport ACL leakage")
	}
	// FDB rule accepts only packets tagged by the host ingress ACL.
	table, fg := managedTable(t, m, 4, false, false)
	deleteGroup := make([]byte, 64)
	deleteGroup[16] = 4
	binary.BigEndian.PutUint32(deleteGroup[20:], table)
	binary.BigEndian.PutUint32(deleteGroup[24:], fg)
	mustCommand(t, m, 0x934, deleteGroup)
	createGroup := make([]byte, 1024)
	createGroup[16] = 4
	binary.BigEndian.PutUint32(createGroup[20:], table)
	binary.BigEndian.PutUint32(createGroup[36:], 7)
	createGroup[63] = 8
	binary.BigEndian.PutUint32(section(createGroup, "create_flow_group_in", "match_criteria")[236:], 0xffff0000)
	fg = mustCommand(t, m, 0x933, createGroup)
	forward := managedRule(table, fg, 0, 4, 0, 0, 4, 0, uplinkVport)
	binary.BigEndian.PutUint32(section(forward[64:], "flow_context", "match_value")[236:], 0x12340000)
	mustCommand(t, m, 0x936, forward)
	host.rx = append(host.rx, bytes.Clone(frame))
	m.ForwardManaged()
	if len(wire.tx) != 1 || !bytes.Equal(wire.tx[0], frame) {
		t.Fatal("metadata match forwarding")
	}
	free := make([]byte, 16)
	binary.BigEndian.PutUint32(free[8:], header)
	if firmware(t, m, 0x941, free, 16)[0] != 6 {
		t.Fatal("freed referenced metadata context")
	}
	// The same table identity is not valid through a different vport selector.
	foreign := bytes.Clone(rule)
	foreign[7] = 1
	binary.BigEndian.PutUint16(foreign[10:], uplinkVport)
	if firmware(t, m, 0x936, foreign, 16)[0] != 3 {
		t.Fatal("foreign vport table write")
	}
	drop := ingressRule(acl, group, hostVport, 2, 0)
	drop[7] = 1
	mustCommand(t, m, 0x936, drop)
	mustCommand(t, m, 0x941, free)
	host.rx = append(host.rx, bytes.Clone(frame))
	m.ForwardManaged()
	if len(wire.tx) != 1 {
		t.Fatal("ingress DROP escaped")
	}
	reset := make([]byte, 64)
	reset[7], reset[8], reset[16] = 1, 0x80, 3
	mustCommand(t, m, 0x92f, reset)
	match, ok, err = m.ingressMatch(hostVport, 0, frame)
	if !ok || err != nil || binary.BigEndian.Uint32(match[236:]) != 0 {
		t.Fatal("reset root did not restore default ALLOW")
	}
}

func TestIngressMetadataAuthorityAndLifetime(t *testing.T) {
	m, _ := newTestModel(t)
	m.ConfigureFunction(true, true, 9, nil)
	m.enabled, m.initialized = true, true
	m.userContexts[7] = true
	for _, mutate := range []func([]byte){func(in []byte) { in[3] = 7 }, func(in []byte) { in[12] = 4 }, func(in []byte) { in[17] = 0x52 }, func(in []byte) { in[16] = 0x30 }} {
		in := metadataRequest(1)
		mutate(in)
		if firmware(t, m, 0x940, in, 16)[0] != 3 {
			t.Fatal("unsupported metadata context")
		}
	}
	for i := 0; i < ingressMetadataLimit; i++ {
		mustCommand(t, m, 0x940, metadataRequest(uint32(i)))
	}
	if firmware(t, m, 0x940, metadataRequest(1), 16)[0] != 0xf {
		t.Fatal("context bound")
	}
	pass := make([]byte, 272)
	pass[15] = 0x10
	pass[17] = 1
	mustCommand(t, m, 0x753, pass)
	query := make([]byte, 16)
	if firmware(t, m, 0x752, query, 272)[17] != 1 {
		t.Fatal("manager pass readback")
	}
	pass[8] = 0x80
	if firmware(t, m, 0x753, pass, 16)[0] != 3 {
		t.Fatal("host enabled metadata transport")
	}
	if firmware(t, m, 0x103, make([]byte, 16), 16)[0] != 6 {
		t.Fatal("live metadata contexts did not block teardown")
	}
	m.Reset()
	if len(m.modifyHeaders) != 0 || len(m.ingressRoots) != 0 || m.managerC0Pass {
		t.Fatal("reset retained ingress metadata")
	}
}

func TestManagerC0PassControlsRepresentorReceive(t *testing.T) {
	m, mem, host, _ := managedFixture(t)
	header := mustCommand(t, m, 0x940, metadataRequest(0x1234))
	acl, ag := ingressTable(t, m, hostVport)
	mustCommand(t, m, 0x936, ingressRule(acl, ag, hostVport, 1|0x40, header))
	fdb, fg := managedTable(t, m, 4, true, false)
	mustCommand(t, m, 0x936, managedRule(fdb, fg, 0, 4, hostVport, 0, 4, 0, managerVport))
	td := mustCommand(t, m, 0x816, make([]byte, 16))
	tirIn := make([]byte, 272)
	set(tirIn[32:], "tirc", "transport_domain", uint64(td))
	set(tirIn[32:], "tirc", "inline_rqn", 1)
	tir := mustCommand(t, m, 0x900, tirIn)
	create := make([]byte, 64)
	set(create[24:], "flow_table_context", "log_size", 3)
	nic := mustCommand(t, m, 0x930, create)
	group := make([]byte, 1024)
	binary.BigEndian.PutUint32(group[20:], nic)
	binary.BigEndian.PutUint32(group[36:], 7)
	group[63] = 8
	binary.BigEndian.PutUint32(section(group, "create_flow_group_in", "match_criteria")[236:], 0xffff0000)
	ng := mustCommand(t, m, 0x933, group)
	root := make([]byte, 64)
	binary.BigEndian.PutUint32(root[20:], nic)
	mustCommand(t, m, 0x92f, root)
	receive := managedRule(nic, ng, 0, 0, 0, 0, 4, 2, tir)
	binary.BigEndian.PutUint32(section(receive[64:], "flow_context", "match_value")[236:], 0x12340000)
	mustCommand(t, m, 0x936, receive)
	frame := ethernetFrame()
	wqe := mem.data[0x51000:0x51010]
	binary.BigEndian.PutUint32(wqe, 16384)
	binary.BigEndian.PutUint32(wqe[4:], 0x144)
	binary.BigEndian.PutUint64(wqe[8:], 0x61000)
	binary.BigEndian.PutUint32(mem.data[0x30018:], 1)
	host.rx = append(host.rx, bytes.Clone(frame))
	m.ForwardManaged()
	if m.cqs[2].producer != 0 {
		t.Fatal("disabled pass leaked C0 to NIC receive")
	}
	pass := make([]byte, 272)
	pass[15], pass[17] = 0x10, 1
	mustCommand(t, m, 0x753, pass)
	host.rx = append(host.rx, bytes.Clone(frame))
	m.ForwardManaged()
	if m.cqs[2].producer != 1 || !bytes.Equal(mem.data[0x61000:0x61000+len(frame)], frame) {
		t.Fatal("enabled pass did not reach manager DMA")
	}
}

func TestStockSendToVportMetadataGroup(t *testing.T) {
	m, _ := newTestModel(t)
	m.embedded, m.initialized = true, true
	create := make([]byte, 64)
	create[16] = 4
	set(create[24:], "flow_table_context", "log_size", 11)
	table := mustCommand(t, m, 0x930, create)
	raw, err := os.ReadFile("testdata/stock-send-to-vport-metadata-group.hex")
	if err != nil {
		t.Fatal(err)
	}
	in, err := hex.DecodeString(strings.TrimSpace(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	binary.BigEndian.PutUint32(in[20:], table)
	// Stock enables MISC (bit 1) plus MISC2 (bit 3), combining SQN and C0.
	if in[63] != 0xa {
		t.Fatal("capture changed")
	}
	mustCommand(t, m, 0x933, in)
}

func TestBridgeSparseFDBIndexRange(t *testing.T) {
	m, _, host, wire := managedFixture(t)
	create := make([]byte, 64)
	create[16] = 4
	set(create[24:], "flow_table_context", "log_size", 20)
	table := mustCommand(t, m, 0x930, create)
	group := make([]byte, 1024)
	group[16] = 4
	binary.BigEndian.PutUint32(group[20:], table)
	binary.BigEndian.PutUint32(group[28:], (1<<20)-1)
	binary.BigEndian.PutUint32(group[36:], (1<<20)-1)
	fg := mustCommand(t, m, 0x933, group)
	mustCommand(t, m, 0x936, managedRule(table, fg, (1<<20)-1, 4, 0, 0, 4, 0, uplinkVport))
	root := make([]byte, 64)
	root[16] = 4
	binary.BigEndian.PutUint32(root[20:], table)
	mustCommand(t, m, 0x92f, root)
	frame := ethernetFrame()
	host.rx = append(host.rx, bytes.Clone(frame))
	m.ForwardManaged()
	if len(wire.tx) != 1 || !bytes.Equal(wire.tx[0], frame) || len(m.tables[table].entries) != 1 {
		t.Fatal("sparse upper-index forwarding")
	}
	binary.BigEndian.PutUint32(group[28:], 1<<20)
	binary.BigEndian.PutUint32(group[36:], 1<<20)
	if firmware(t, m, 0x933, group, 16)[0] != 3 {
		t.Fatal("group outside table address space")
	}
	create[16] = 0
	if firmware(t, m, 0x930, create, 16)[0] != 3 {
		t.Fatal("NIC acquired FDB size")
	}
}

func TestStockBridgeTableReformatPermission(t *testing.T) {
	m, _, _, _ := managedFixture(t)
	next, _ := managedTable(t, m, 4, false, false)
	// Stock Ubuntu bridge ingress CREATE_FLOW_TABLE: reformat permission,
	// level 180, log_size 20, miss to an existing FDB table.
	in, err := hex.DecodeString("09300000000000000000000000000000040000000000000081b400140000000d0000000000000000000000000000000000000000000000000000000000000000")
	if err != nil {
		t.Fatal(err)
	}
	set(in[24:], "flow_table_context", "table_miss_id", uint64(next))
	table := mustCommand(t, m, 0x930, in)
	groupIn := make([]byte, 1024)
	groupIn[16] = 4
	binary.BigEndian.PutUint32(groupIn[20:], table)
	group := mustCommand(t, m, 0x933, groupIn)
	rule := managedRule(table, group, 0, 4, 0, 0, 4, 0, uplinkVport)
	set(rule[64:], "flow_context", "action", 0x14)
	if firmware(t, m, 0x936, rule, 16)[0] != 3 {
		t.Fatal("table permission accepted unsupported packet reformat action")
	}
	for _, flag := range []byte{0x40, 0x20, 0x10} {
		in[24] = 0x81 | flag
		if firmware(t, m, 0x930, in, 16)[0] != 3 {
			t.Fatalf("accepted unsupported flag %x", flag)
		}
	}
	in[16], in[24] = 0, 0x80
	set(in[24:], "flow_table_context", "level", 1)
	set(in[24:], "flow_table_context", "log_size", 16)
	set(in[24:], "flow_table_context", "table_miss_id", 0)
	if firmware(t, m, 0x930, in, 16)[0] != 3 {
		t.Fatal("NIC inherited FDB reformat permission")
	}
}
