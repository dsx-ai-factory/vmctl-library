// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/nvidia-dev/vmctl/devices/mlx5/ib/management"
	"github.com/nvidia-dev/vmctl/devices/mlx5/ib/transport"
)

func ibManagementRequest() transport.Packet {
	mad := make([]byte, management.MADSize)
	mad[0], mad[1], mad[2], mad[3] = 1, management.ClassDirectedRoute, 1, management.MethodGet
	mad[6], mad[7] = 1, 1
	binary.BigEndian.PutUint64(mad[8:16], 0x123456789abcdef0)
	binary.BigEndian.PutUint16(mad[16:18], management.AttrNodeInfo)
	binary.BigEndian.PutUint16(mad[32:34], 0xffff)
	binary.BigEndian.PutUint16(mad[34:36], 0xffff)
	mad[129] = 1
	return transport.Packet{Opcode: transport.OpUDSendOnly, SourceLID: 0xffff,
		SourceGeneration: 2, DestinationGeneration: 1,
		DestinationLID: 0xffff, PKey: 0xffff, Payload: mad}
}

func TestInfiniBandDirectedRouteReturnTraversal(t *testing.T) {
	m, _ := ibFirmwareFixture(t, 0xabc0)
	request := ibManagementRequest()
	original := bytes.Clone(request.Payload)
	if err := m.receiveInfiniBandSMP(request); err != nil {
		t.Fatal(err)
	}
	if len(m.ib.managementTX) != 1 {
		t.Fatalf("responses = %d", len(m.ib.managementTX))
	}
	reply, err := transport.Parse(m.ib.managementTX[0][ibSessionHeader:])
	if err != nil {
		t.Fatal(err)
	}
	// Linux v6.12 smi_handle_dr_smp_recv consumes hp=1 at the requester.
	if reply.Payload[6] != 1 || reply.Payload[7] != 1 || reply.Payload[193] != 1 ||
		reply.Payload[3] != management.MethodGetResponse || binary.BigEndian.Uint16(reply.Payload[4:6]) != management.DirectionResponse {
		t.Fatalf("invalid return traversal: %x", reply.Payload)
	}
	if !bytes.Equal(request.Payload, original) || !bytes.Equal(reply.Payload[8:24], original[8:24]) || !bytes.Equal(reply.Payload[128:192], original[128:192]) {
		t.Fatal("SMP transaction/path changed or request was mutated")
	}
	if got := binary.BigEndian.Uint64(reply.Payload[76:84]); got != 0xabc0 {
		t.Fatalf("remote NodeGUID = %#x", got)
	}
}

func TestInfiniBandDirectedRouteRejectsUnreachablePaths(t *testing.T) {
	for _, test := range []struct {
		name string
		edit func(*transport.Packet)
	}{
		{"not-sent", func(p *transport.Packet) { p.Payload[6] = 0 }},
		{"intermediate-hca", func(p *transport.Packet) { p.Payload[7] = 2 }},
		{"past-end", func(p *transport.Packet) { p.Payload[6] = 3 }},
		{"too-many-hops", func(p *transport.Packet) { p.Payload[6], p.Payload[7] = 64, 64 }},
		{"dr-dlid-needs-router", func(p *transport.Packet) { binary.BigEndian.PutUint16(p.Payload[34:36], 1) }},
		{"bad-return-port", func(p *transport.Packet) { p.Payload[6], p.Payload[193] = 2, 2 }},
		{"wrong-lrh-dlid", func(p *transport.Packet) { p.DestinationLID = 123 }},
	} {
		t.Run(test.name, func(t *testing.T) {
			m, _ := ibFirmwareFixture(t, 0xabc0)
			request := ibManagementRequest()
			test.edit(&request)
			before := m.ib.port.Snapshot()
			if err := m.receiveInfiniBandSMP(request); err != nil {
				t.Fatal(err)
			}
			if len(m.ib.managementTX) != 0 || m.ib.port.Snapshot() != before {
				t.Fatal("unreachable SMP generated a response or changed the port")
			}
		})
	}
}

func TestInfiniBandDirectedRouteEndpointHopBounds(t *testing.T) {
	for _, test := range []struct {
		name   string
		hp, hc byte
	}{
		{"zero-hop", 0, 0},
		{"zero-hop-at-sma", 1, 0},
		{"already-at-sma", 2, 1},
		{"last-path-entry", 63, 63},
	} {
		t.Run(test.name, func(t *testing.T) {
			m, _ := ibFirmwareFixture(t, 0xabc0)
			request := ibManagementRequest()
			request.Payload[6], request.Payload[7] = test.hp, test.hc
			if test.hc != 0 && test.hp > test.hc {
				request.Payload[192+int(test.hc)] = 1
			}
			if err := m.receiveInfiniBandSMP(request); err != nil {
				t.Fatal(err)
			}
			if len(m.ib.managementTX) != 1 {
				t.Fatalf("responses = %d", len(m.ib.managementTX))
			}
			reply, err := transport.Parse(m.ib.managementTX[0][ibSessionHeader:])
			if err != nil {
				t.Fatal(err)
			}
			if reply.Payload[6] != test.hc || test.hc != 0 && reply.Payload[192+int(test.hc)] != 1 {
				t.Fatal("endpoint returned an invalid hop pointer or ingress port")
			}
		})
	}
}

func TestInfiniBandPCAPUsesLinuxCapabilityWord(t *testing.T) {
	m, _ := ibFirmwareFixture(t, 0xabc0)
	in := make([]byte, 36)
	binary.BigEndian.PutUint16(in[10:12], 0x5001)
	in[17] = 1
	// Linux v6.12 mlx5_set_port_caps writes caps_127_96, the first word
	// of the 128-bit mask, despite the IB capability mask being 32 bits.
	binary.BigEndian.PutUint32(in[20:24], 2)
	out := firmware(t, m, 0x805, in, len(in))
	if out[0] != 0 || !m.ib.port.Snapshot().SMEnabled || binary.BigEndian.Uint32(out[20:24])&2 == 0 {
		t.Fatalf("SM registration failed: %x", out)
	}
	in[7] = 1 // Read must not apply the zero input mask.
	clear(in[20:24])
	out = firmware(t, m, 0x805, in, len(in))
	if out[0] != 0 || !m.ib.port.Snapshot().SMEnabled || binary.BigEndian.Uint32(out[20:24])&2 == 0 {
		t.Fatalf("PCAP read changed SM registration: %x", out)
	}
	in[7] = 0
	binary.BigEndian.PutUint32(in[32:36], 2)
	out = firmware(t, m, 0x805, in, len(in))
	if out[0] != 0 || m.ib.port.Snapshot().SMEnabled {
		t.Fatalf("low capability word unexpectedly enabled SM: %x", out)
	}
}

func TestInfiniBandQP0DelegatesSMInfoToRegisteredGuestSM(t *testing.T) {
	for _, test := range []struct {
		name      string
		sm        bool
		attribute uint16
		guest     bool
	}{
		{"no-sm", false, management.AttrSMInfo, false},
		{"registered-sm", true, management.AttrSMInfo, true},
		{"node-info-stays-in-sma", true, management.AttrNodeInfo, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			a, am, b, bm, aq, bq := ibPair(t, 7)
			if aq != 0 || bq != 0 {
				t.Fatalf("QP0 IDs = %d, %d", aq, bq)
			}
			// QP0 management must work before the subnet manager activates
			// the data port. Only physical link readiness is required.
			for _, m := range []*Model{a, b} {
				m.ib.port.SetLink(false)
				m.ib.port.SetLink(true)
			}
			b.ib.port.SetSMEnabled(test.sm)
			request := ibManagementRequest()
			binary.BigEndian.PutUint16(request.Payload[16:18], test.attribute)
			copy(am.data[0x60000:], request.Payload)
			for _, mem := range []*memory{am, bm} {
				ibSGE(mem.data[0x50000:], 0x70000, 40+management.MADSize)
				binary.BigEndian.PutUint32(mem.data[0x30010:], 1)
			}
			// Linux v6.12 mlx5_wqe_datagram_seg: 16-byte control,
			// 48-byte AV (Q_Key at0, DQPN at8, RLID at14), then SGE.
			w := am.data[0x50080:0x50100]
			w[3], w[11] = 0x0a, 8
			binary.BigEndian.PutUint32(w[4:], 5)
			binary.BigEndian.PutUint32(w[16:], 0x80000000)
			binary.BigEndian.PutUint16(w[30:], 0xffff)
			ibSGE(w[64:], 0x60000, management.MADSize)
			binary.BigEndian.PutUint32(am.data[0x30014:], 2)
			a.ringSQ(2, aq)
			ibPump(t, a, b)
			if a.cqs[1].producer != 1 || am.data[0x4003f] != 0 {
				t.Fatalf("QP0 send CQE=%x", am.data[0x40000:0x40040])
			}
			if test.guest {
				if a.cqs[2].producer != 0 || b.cqs[2].producer != 1 || !bytes.Equal(bm.data[0x70028:0x70128], request.Payload) {
					t.Fatal("SMInfo was not delivered intact to the registered guest SM")
				}
			} else if b.cqs[2].producer != 0 || a.cqs[2].producer != 1 || am.data[0x7002b] != management.MethodGetResponse {
				t.Fatal("SMA-owned request was not answered through QP0")
			}
			if a.ib.port.Snapshot().State != management.StateInit || b.ib.port.Snapshot().State != management.StateInit {
				t.Fatal("QP0 traffic fabricated an ACTIVE port")
			}
		})
	}
}
