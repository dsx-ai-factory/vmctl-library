// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package management

import (
	"bytes"
	"encoding/binary"
	"errors"
	"strings"
	"testing"

	"github.com/nvidia-dev/vmctl/internal/diagnostic"
)

func testPort(t *testing.T) *Port {
	t.Helper()
	p, err := New(Config{
		NodeGUID: 0x1122334455667788, PortGUID: 0x1122334455667789,
		SystemGUID: 0x1122334455667780, DeviceID: 0x1017,
		Revision: 1, Description: "test HCA",
	})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func mad(method byte, attribute uint16, modifier uint32) []byte {
	b := make([]byte, MADSize)
	b[0], b[1], b[2], b[3] = 1, ClassLIDRouted, 1, method
	binary.BigEndian.PutUint64(b[8:16], 0x1122334455667788)
	binary.BigEndian.PutUint16(b[16:18], attribute)
	binary.BigEndian.PutUint32(b[20:24], modifier)
	return b
}

func requireReply(t *testing.T, p *Port, request []byte) []byte {
	t.Helper()
	reply, err := p.HandleMAD(request)
	if err != nil {
		t.Fatal(err)
	}
	if len(reply) != MADSize || reply[3] != MethodGetResponse || binary.BigEndian.Uint16(reply[4:6])&^DirectionResponse != 0 {
		t.Fatalf("invalid successful reply: %x", reply)
	}
	return reply
}

func requireRejection(t *testing.T, p *Port, request []byte, status uint16) {
	t.Helper()
	before := p.Snapshot()
	reply, err := p.HandleMAD(request)
	var protocol *ProtocolError
	var diagnosticError *diagnostic.Error
	if !errors.As(err, &protocol) || protocol.Status != status || !errors.As(err, &diagnosticError) {
		t.Fatalf("got error %v, want protocol status %#x retaining diagnostic", err, status)
	}
	if len(reply) != MADSize || binary.BigEndian.Uint16(reply[4:6])&^DirectionResponse != status {
		t.Fatalf("wire reply does not preserve status %#x: %x", status, reply)
	}
	if before != p.Snapshot() {
		t.Fatal("rejected management request changed port state")
	}
}

func TestNodeDiscoveryUsesConfiguredIdentity(t *testing.T) {
	p := testPort(t)
	reply := requireReply(t, p, mad(MethodGet, AttrNodeInfo, 0))
	data := reply[64:128]
	if !bytes.Equal(data[:4], []byte{1, 1, 1, 1}) {
		t.Fatalf("unexpected version/node type/port count: %x", data[:4])
	}
	// NodeInfo layout is independent of host byte order and Go struct padding.
	want := []byte{
		0x11, 0x22, 0x33, 0x44, 0x55, 0x66, 0x77, 0x80,
		0x11, 0x22, 0x33, 0x44, 0x55, 0x66, 0x77, 0x88,
		0x11, 0x22, 0x33, 0x44, 0x55, 0x66, 0x77, 0x89,
		0x00, 0x80, 0x10, 0x17, 0x00, 0x00, 0x00, 0x01,
		0x01, 0x00, 0x02, 0xc9,
	}
	if !bytes.Equal(data[4:40], want) || !bytes.Equal(data[40:], make([]byte, 24)) {
		t.Fatalf("unexpected NodeInfo wire bytes: %x", data)
	}
	description := requireReply(t, p, mad(MethodGet, AttrNodeDescription, 0))
	if string(description[64:72]) != "test HCA" || !bytes.Equal(description[72:128], make([]byte, 56)) {
		t.Fatalf("unexpected NodeDescription: %q", description[64:128])
	}
	port := requireReply(t, p, mad(MethodGet, AttrPortInfo, 1))[64:128]
	if binary.BigEndian.Uint16(port[16:18]) != 0 || port[32]&15 != StateDown || port[33]>>4 != PhysicalPolling {
		t.Fatalf("cold port fabricated addressing/activation: %x", port)
	}
	if port[41]&15 != 5 || port[37]>>4 != 1 || port[50] != 8 || binary.BigEndian.Uint32(port[20:24]) != 1<<11 {
		t.Fatalf("unexpected capabilities: %x", port)
	}
}

func TestDirectedRouteResponsePreservesRoutingAndTransaction(t *testing.T) {
	p := testPort(t)
	request := mad(MethodGet, AttrNodeInfo, 0)
	request[1], request[6], request[7] = ClassDirectedRoute, 2, 1
	binary.BigEndian.PutUint16(request[32:34], 0xffff)
	binary.BigEndian.PutUint16(request[34:36], 0xffff)
	request[129], request[193] = 1, 1
	before := bytes.Clone(request)
	reply := requireReply(t, p, request)
	if !bytes.Equal(request, before) {
		t.Fatal("request buffer changed")
	}
	if binary.BigEndian.Uint16(reply[4:6]) != DirectionResponse || reply[6] != 2 || reply[7] != 1 {
		t.Fatalf("wrong DR response control fields: %x", reply[:8])
	}
	if !bytes.Equal(reply[8:24], request[8:24]) || !bytes.Equal(reply[32:64], request[32:64]) || !bytes.Equal(reply[128:], request[128:]) {
		t.Fatal("response lost routing or transaction identity")
	}
	request[3] = 3
	requireRejection(t, p, request, StatusUnsupportedMethod)
	reply, err := p.HandleMAD(request)
	if err == nil || binary.BigEndian.Uint16(reply[4:6]) != DirectionResponse|StatusUnsupportedMethod {
		t.Fatalf("error reply lost DR direction: %x, %v", reply, err)
	}
}

func portSet(p *Port, state byte, lid, smlid uint16) []byte {
	request := mad(MethodSet, AttrPortInfo, 1)
	data := p.PortInfo()
	copy(request[64:128], data[:])
	request[64+32] = state // state value, no read-only speed bits needed
	request[64+33] = 0     // no physical-state change
	binary.BigEndian.PutUint16(request[64+16:64+18], lid)
	binary.BigEndian.PutUint16(request[64+18:64+20], smlid)
	return request
}

func TestSubnetManagerOwnsActivationAndReconnect(t *testing.T) {
	p := testPort(t)
	p.SetLink(true)
	if p.Snapshot().State != StateInit {
		t.Fatal("connected fresh port did not enter INIT")
	}
	requireRejection(t, p, portSet(p, StateActive, 1, 1), StatusInvalidField)
	requireRejection(t, p, portSet(p, StateArmed, 0, 0), StatusInvalidField)
	reply := requireReply(t, p, portSet(p, StateArmed, 2, 1))
	if reply[64+32]&15 != StateArmed || binary.BigEndian.Uint16(reply[64+16:]) != 2 {
		t.Fatalf("SM configuration not reflected in reply: %x", reply[64:128])
	}
	requireReply(t, p, portSet(p, StateActive, 2, 1))
	if p.Snapshot().State != StateActive {
		t.Fatal("SM could not activate addressed ARMED port")
	}
	p.SetLink(true)
	if p.Snapshot().State != StateActive {
		t.Fatal("repeated connectivity observation reset active port")
	}
	p.SetSMEnabled(true)
	p.SetSMEnabled(false)
	if p.Snapshot().State != StateActive {
		t.Fatal("stopping the SM changed an already-configured data port")
	}
	p.SetLink(false)
	if p.Snapshot().State != StateDown || p.Snapshot().PhysicalState != PhysicalPolling {
		t.Fatal("link loss not reflected")
	}
	requireRejection(t, p, portSet(p, StateActive, 2, 1), StatusInvalidField)
	p.SetLink(true)
	if p.Snapshot().State != StateInit || p.Snapshot().LID != 2 {
		t.Fatal("reconnect must require activation while retaining subnet addressing")
	}
	requireReply(t, p, portSet(p, StateArmed, 2, 1))
	requireReply(t, p, portSet(p, StateActive, 2, 1))
	identity := p.Snapshot().PortGUID
	p.Reset()
	if p.Snapshot().State != StateInit || p.Snapshot().LID != 0 || p.Snapshot().PortGUID != identity || p.Snapshot().SMEnabled {
		t.Fatalf("reset retained volatile configuration or lost identity: %+v", p.Snapshot())
	}
}

func TestPortConfigurationValidationIsAtomic(t *testing.T) {
	p := testPort(t)
	p.SetLink(true)
	cases := map[string]func([]byte){
		"MTU":               func(b []byte) { b[100] = 0x60 },
		"M_Key":             func(b []byte) { b[64] = 1 },
		"LMC":               func(b []byte) { b[98] = 1 },
		"link width":        func(b []byte) { b[93] = 2 },
		"link speed":        func(b []byte) { b[99] = 2 },
		"multiple VLs":      func(b []byte) { b[107] = 0x20 },
		"switch partitions": func(b []byte) { b[107] = 0x11 },
		"subnet prefix":     func(b []byte) { clear(b[72:80]) },
		"multicast LID":     func(b []byte) { binary.BigEndian.PutUint16(b[80:82], 0xc000) },
		"invalid state":     func(b []byte) { b[96] = 5 },
		"link-down state":   func(b []byte) { b[97] = 7 },
	}
	for name, modify := range cases {
		t.Run(name, func(t *testing.T) {
			request := portSet(p, StateArmed, 2, 1)
			modify(request)
			requireRejection(t, p, request, StatusInvalidField)
		})
	}
	request := portSet(p, StateArmed, 2, 1)
	request[100] = 0x37 // 1024-byte MTU and master SM SL 7
	request[115] = 20
	reply := requireReply(t, p, request)
	if reply[100] != 0x37 || p.Snapshot().MTU != 3 || p.Snapshot().SML != 7 || p.Snapshot().SubnetTimeout != 20 {
		t.Fatalf("valid port configuration was not stored: %+v", p.Snapshot())
	}
}

func TestPortAdministrativeDisable(t *testing.T) {
	p := testPort(t)
	p.SetLink(true)
	requireReply(t, p, portSet(p, StateArmed, 2, 1))
	requireReply(t, p, portSet(p, StateActive, 2, 1))
	request := portSet(p, StateDown, 2, 1)
	request[97] = PhysicalDisabled << 4
	requireReply(t, p, request)
	if p.Snapshot().PhysicalState != PhysicalDisabled || p.Snapshot().State != StateDown {
		t.Fatal("disable did not bring port down")
	}
	p.SetLink(true)
	if p.Snapshot().PhysicalState != PhysicalDisabled {
		t.Fatal("idempotent cable observation defeated administrative disable")
	}
	p.SetLink(false)
	p.SetLink(true)
	if p.Snapshot().PhysicalState != PhysicalDisabled || p.Snapshot().State != StateDown {
		t.Fatal("reconnecting the cable defeated administrative disable")
	}
	request = portSet(p, 0, 2, 1)
	request[97] = PhysicalLinkUp << 4
	requireRejection(t, p, request, StatusInvalidField)
	request = portSet(p, 0, 2, 1)
	request[97] = PhysicalPolling << 4
	requireReply(t, p, request)
	if p.Snapshot().State != StateInit || p.Snapshot().PhysicalState != PhysicalLinkUp {
		t.Fatal("reenabling connected port did not return to INIT")
	}
}

func TestPartitionTableAndMembership(t *testing.T) {
	p := testPort(t)
	request := mad(MethodSet, AttrPKeyTable, 1)
	binary.BigEndian.PutUint16(request[64:66], 0x8001)
	binary.BigEndian.PutUint16(request[126:128], 0x0001)
	reply := requireReply(t, p, request)
	if !bytes.Equal(reply[64:128], request[64:128]) {
		t.Fatal("P_Key SET reply did not echo actual table")
	}
	full, err := p.PKey(32)
	if err != nil {
		t.Fatal(err)
	}
	limited, err := p.PKey(63)
	if err != nil {
		t.Fatal(err)
	}
	if full != 0x8001 || limited != 1 {
		t.Fatalf("wrong table block indexing: %#x, %#x", full, limited)
	}
	if !PartitionMatches(full, limited) || !PartitionMatches(limited, full) || !PartitionMatches(full, full) || PartitionMatches(limited, limited) || PartitionMatches(full, 0x8002) || PartitionMatches(0x8000, 0x8000) {
		t.Fatal("partition membership checks violated full/limited matching")
	}
	for _, index := range []uint16{128, 0xffff} {
		if _, err := p.PKey(index); err == nil {
			t.Fatalf("out-of-range index %d accepted", index)
		}
	}
	requireRejection(t, p, mad(MethodSet, AttrPKeyTable, 4), StatusInvalidField)
	snapshot := p.Snapshot()
	snapshot.PKeys[32] = 0xffff
	if p.Snapshot().PKeys[32] != 0x8001 {
		t.Fatal("snapshot aliases live P_Key table")
	}
}

func TestGUIDTableAndGIDEncoding(t *testing.T) {
	p := testPort(t)
	request := mad(MethodSet, AttrGUIDInfo, 0)
	binary.BigEndian.PutUint64(request[64:72], p.Snapshot().PortGUID)
	binary.BigEndian.PutUint64(request[72:80], 0x8877665544332211)
	requireReply(t, p, request)
	gid, err := p.GID(1)
	if err != nil {
		t.Fatal(err)
	}
	want := [16]byte{0xfe, 0x80, 0, 0, 0, 0, 0, 0, 0x88, 0x77, 0x66, 0x55, 0x44, 0x33, 0x22, 0x11}
	if gid != want {
		t.Fatalf("GID got %x, want %x", gid, want)
	}
	unused, err := p.GID(7)
	if err != nil || unused != ([16]byte{}) {
		t.Fatalf("unused GID must be zero: %x, %v", unused, err)
	}
	if _, err := p.GID(8); err == nil {
		t.Fatal("accepted out-of-range GID")
	}
	binary.BigEndian.PutUint64(request[80:88], 0x8877665544332211)
	requireRejection(t, p, request, StatusInvalidField)
	clear(request[80:88])
	clear(request[64:72])
	requireRejection(t, p, request, StatusInvalidField)
	requireRejection(t, p, mad(MethodGet, AttrGUIDInfo, 1), StatusInvalidField)
}

func TestSMStateComesFromManager(t *testing.T) {
	p := testPort(t)
	requireRejection(t, p, mad(MethodGet, AttrSMInfo, 0), StatusUnsupportedAttr)
	p.SetSMEnabled(true)
	// Becoming an SM-capable port is not evidence of an elected master.
	requireRejection(t, p, mad(MethodGet, AttrSMInfo, 0), StatusUnsupportedAttr)
	info := SMInfo{GUID: p.Snapshot().PortGUID, Activity: 23, Priority: 5, State: 3}
	if err := p.SetSMInfo(info); err != nil {
		t.Fatal(err)
	}
	reply := requireReply(t, p, mad(MethodGet, AttrSMInfo, 0))
	if binary.BigEndian.Uint64(reply[64:72]) != info.GUID || binary.BigEndian.Uint32(reply[80:84]) != 23 || reply[84] != 0x53 {
		t.Fatalf("wrong SM state reply: %x", reply[64:128])
	}
	requireRejection(t, p, mad(MethodSet, AttrSMInfo, 0), StatusUnsupportedAttr)
	p.SetSMEnabled(false)
	requireRejection(t, p, mad(MethodGet, AttrSMInfo, 0), StatusUnsupportedAttr)
	if err := p.SetSMInfo(info); err == nil {
		t.Fatal("unregistered SM updated local SMInfo")
	}
}

func TestMalformedMADsAndUnsupportedAttributes(t *testing.T) {
	p := testPort(t)
	for _, length := range []int{0, 1, 24, 64, 255, 257, 4096} {
		if reply, err := p.HandleMAD(make([]byte, length)); reply != nil || err == nil {
			t.Fatalf("bad length %d produced reply %x, error %v", length, reply, err)
		}
	}
	for _, modify := range []func([]byte){
		func(b []byte) { b[1] = 3 },
		func(b []byte) { b[3] = MethodGetResponse },
		func(b []byte) { b[4] = 0x80 },
	} {
		request := mad(MethodGet, AttrNodeInfo, 0)
		modify(request)
		if reply, err := p.HandleMAD(request); reply != nil || err == nil {
			t.Fatalf("nonrequest produced reply %x, error %v", reply, err)
		}
	}
	cases := []struct {
		modify func([]byte)
		status uint16
	}{
		{func(b []byte) { b[0] = 2 }, StatusBadVersion},
		{func(b []byte) { b[2] = 2 }, StatusBadVersion},
		{func(b []byte) { b[3] = 3 }, StatusUnsupportedMethod},
		{func(b []byte) { b[16], b[17] = 0xff, 0xff }, StatusUnsupportedAttr},
		{func(b []byte) { b[23] = 1 }, StatusInvalidField},
		{func(b []byte) { b[31] = 1 }, StatusInvalidField},
		{func(b []byte) { b[1], b[7] = ClassDirectedRoute, 64 }, StatusInvalidField},
		{func(b []byte) { b[1], b[6], b[7] = ClassDirectedRoute, 3, 1 }, StatusInvalidField},
		{func(b []byte) { b[19] = 1 }, StatusInvalidField},
	}
	for _, tc := range cases {
		request := mad(MethodGet, AttrNodeInfo, 0)
		tc.modify(request)
		requireRejection(t, p, request, tc.status)
	}
	request := mad(MethodGet, AttrPortInfo, 2)
	_, err := p.HandleMAD(request)
	if err == nil || !strings.Contains(err.Error(), "attribute modifier: 0x2") || !strings.Contains(err.Error(), "port GUID: 1122334455667789") {
		t.Fatalf("diagnostic lost operation/owner context: %v", err)
	}
}

func TestInvalidIdentity(t *testing.T) {
	valid := Config{NodeGUID: 1, PortGUID: 2, DeviceID: 0x1017}
	for _, modify := range []func(*Config){
		func(c *Config) { c.NodeGUID = 0 },
		func(c *Config) { c.PortGUID = 0 },
		func(c *Config) { c.DeviceID = 0 },
		func(c *Config) { c.VendorID = 1 << 24 },
		func(c *Config) { c.Description = strings.Repeat("x", 65) },
	} {
		config := valid
		modify(&config)
		if p, err := New(config); p != nil || err == nil {
			t.Fatalf("accepted invalid identity: %+v", config)
		}
	}
}

func FuzzHandleMAD(f *testing.F) {
	f.Add(mad(MethodGet, AttrNodeInfo, 0))
	f.Add(mad(MethodSet, AttrPKeyTable, 0))
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, request []byte) {
		p := testPort(t)
		p.SetLink(true)
		before := p.Snapshot()
		reply, err := p.HandleMAD(request)
		if err != nil && p.Snapshot() != before {
			t.Fatal("rejected MAD changed state")
		}
		if reply != nil && (len(reply) != MADSize || reply[3] != MethodGetResponse) {
			t.Fatal("invalid reply framing")
		}
	})
}
