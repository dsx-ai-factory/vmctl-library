// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/nvidia-dev/vmctl/devices/mlx5/ib/management"
)

func ibPMARequest(attribute uint16) []byte {
	in := make([]byte, 272)
	in[11] = 1
	mad := in[16:]
	mad[0], mad[1], mad[2], mad[3] = 1, ibClassPerformance, 1, management.MethodGet
	binary.BigEndian.PutUint64(mad[8:16], 0x8192a3b4c5d6e7f8)
	binary.BigEndian.PutUint16(mad[16:18], attribute)
	if attribute != ibPMAClassPortInfo {
		mad[65] = 1
	}
	return in
}

func TestInfiniBandPMAClassPortInfoHasCompleteWireHeader(t *testing.T) {
	m, _ := ibFirmwareFixture(t, 0x100)
	for _, modifier := range []byte{0, 3} { // Wire request and internal driver query.
		in := ibPMARequest(ibPMAClassPortInfo)
		in[7] = modifier
		original := bytes.Clone(in)
		out := firmware(t, m, 0x50d, in, 272)
		mad := out[16:]
		if out[0] != 0 || !bytes.Equal(mad[:3], []byte{1, 4, 1}) || mad[3] != management.MethodGetResponse || !allZero(mad[4:8]) {
			t.Fatalf("invalid PMA wire response header: %x", out[:40])
		}
		if !bytes.Equal(mad[8:24], in[24:40]) || !bytes.Equal(in[2:], original[2:]) {
			t.Fatal("PMA changed the transaction identity or request")
		}
		data := mad[64:]
		if data[0] != 1 || data[1] != 1 || binary.BigEndian.Uint16(data[2:4]) != 1<<9 || binary.BigEndian.Uint32(data[4:8]) != 18 {
			t.Fatalf("invalid ClassPortInfo: %x", data[:8])
		}
		if !allZero(mad[24:64]) || !allZero(data[8:]) {
			t.Fatal("PMA advertised unimplemented redirects, traps, or capabilities")
		}
	}
}

func TestInfiniBandPMACounterUnitsAndSaturation(t *testing.T) {
	m, _ := ibFirmwareFixture(t, 0x100)
	m.ibCounters.tx = trafficCount{packets: 7, octets: 1027}
	m.ibCounters.rx = trafficCount{packets: 11, octets: 261}
	m.ibCounters.txErrors.packets = 5
	m.ibCounters.rxErrors.packets = 9
	for _, attribute := range []uint16{ibPMAPortCounters, ibPMAPortCountersExt} {
		out := firmware(t, m, 0x50d, ibPMARequest(attribute), 272)
		data := out[80:]
		if out[0] != 0 || binary.BigEndian.Uint16(out[20:22]) != 0 || data[1] != 1 {
			t.Fatalf("PMA attribute %#x failed: %x", attribute, out[:84])
		}
		for i, value := range []uint64{256, 65, 7, 11} {
			got := uint64(binary.BigEndian.Uint32(data[24+4*i:]))
			if attribute == ibPMAPortCountersExt {
				got = binary.BigEndian.Uint64(data[8+8*i:])
			}
			if got != value {
				t.Fatalf("attribute %#x counter%d = %d, want%d", attribute, i, got, value)
			}
		}
		if attribute == ibPMAPortCounters {
			if binary.BigEndian.Uint16(data[8:10]) != 9 || binary.BigEndian.Uint16(data[14:16]) != 5 {
				t.Fatal("basic PMA counters lost modeled errors")
			}
		} else if binary.BigEndian.Uint64(data[40:48]) != 7 || binary.BigEndian.Uint64(data[48:56]) != 11 || !allZero(data[56:72]) {
			t.Fatal("extended PMA unicast/multicast totals disagree")
		}
	}
	m.ibCounters.tx, m.ibCounters.rx = trafficCount{packets: 1 << 32, octets: 1 << 34}, trafficCount{packets: ^uint64(0), octets: ^uint64(0)}
	m.ibCounters.txErrors.packets, m.ibCounters.rxErrors.packets = 1<<16, ^uint64(0)
	before := m.ibCounters
	out := firmware(t, m, 0x50d, ibPMARequest(ibPMAPortCounters), 272)
	data := out[80:]
	if binary.BigEndian.Uint16(data[8:10]) != 0xffff || binary.BigEndian.Uint16(data[14:16]) != 0xffff {
		t.Fatal("basic PMA errors did not saturate")
	}
	for i := range 4 {
		if binary.BigEndian.Uint32(data[24+4*i:]) != 0xffffffff {
			t.Fatal("basic PMA traffic did not saturate")
		}
	}
	if m.ibCounters != before {
		t.Fatal("PMA GET modified counters")
	}
}

func TestInfiniBandPMARejectsUnsupportedRequestsWithWireStatus(t *testing.T) {
	m, _ := ibFirmwareFixture(t, 0x100)
	m.recordInfiniBandPacket(true, 4096, false)
	for _, test := range []struct {
		name string
		edit func([]byte)
		want uint16
	}{
		{"set", func(mad []byte) { mad[3] = management.MethodSet }, management.StatusUnsupportedMethod},
		{"method", func(mad []byte) { mad[3] = 3 }, management.StatusUnsupportedMethod},
		{"attribute", func(mad []byte) { binary.BigEndian.PutUint16(mad[16:18], 0x10) }, management.StatusUnsupportedAttr},
		{"version", func(mad []byte) { mad[2] = 2 }, management.StatusBadVersion},
		{"modifier", func(mad []byte) { mad[23] = 1 }, management.StatusInvalidField},
		{"port", func(mad []byte) { mad[65] = 2 }, management.StatusInvalidField},
		{"all-ports", func(mad []byte) { mad[65] = 255 }, management.StatusInvalidField},
		{"reserved", func(mad []byte) { mad[24] = 1 }, management.StatusInvalidField},
	} {
		t.Run(test.name, func(t *testing.T) {
			in := ibPMARequest(ibPMAPortCounters)
			test.edit(in[16:])
			before := m.ibCounters
			out := firmware(t, m, 0x50d, in, 272)
			mad := out[16:]
			if out[0] != 0 || mad[3] != management.MethodGetResponse || binary.BigEndian.Uint16(mad[4:6]) != test.want || !bytes.Equal(mad[8:24], in[24:40]) || !allZero(mad[64:]) {
				t.Fatalf("invalid PMA rejection: %x", out)
			}
			if m.ibCounters != before {
				t.Fatal("rejected request modified counters")
			}
		})
	}
	for _, request := range [][]byte{nil, make([]byte, 255), make([]byte, 257), ibPMARequest(ibPMAClassPortInfo)[16:]} {
		if len(request) == 256 {
			request[3] = management.MethodGetResponse
		}
		if reply, err := m.handleInfiniBandPMA(request); err == nil || reply != nil {
			t.Fatal("invalid framing/response generated a PMA reply")
		}
	}
}
