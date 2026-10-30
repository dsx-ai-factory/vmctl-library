// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package model

import "encoding/binary"

type infiniBandCounters struct {
	rx, tx, rxErrors, txErrors                 trafficCount
	baseRX, baseTX, baseRXErrors, baseTXErrors trafficCount
}

// Count the modeled IB packet, excluding its private cable/session envelope.
// RC retransmissions and management packets count as traffic. These are not
// physical-link measurements, and rejected packets are counted separately.
func (m *Model) recordInfiniBandPacket(outbound bool, length int, rejected bool) {
	count := &m.ibCounters.rx
	if outbound {
		count = &m.ibCounters.tx
	}
	if rejected {
		count = &m.ibCounters.rxErrors
		if outbound {
			count = &m.ibCounters.txErrors
		}
	}
	count.packets++
	count.octets += uint64(length)
}

func (m *Model) queryInfiniBandCounters(in, out []byte) {
	c := &m.ibCounters
	for _, row := range []struct {
		offset      int
		value, base trafficCount
	}{
		{16, c.rxErrors, c.baseRXErrors}, {32, c.txErrors, c.baseTXErrors},
		{48, c.rx, c.baseRX}, {64, c.tx, c.baseTX},
	} {
		putCounter(out, row.offset, row.value.packets-row.base.packets)
		putCounter(out, row.offset+8, row.value.octets-row.base.octets)
	}
	if in[24]&0x80 != 0 {
		c.baseRX, c.baseTX, c.baseRXErrors, c.baseTXErrors = c.rx, c.tx, c.rxErrors, c.txErrors
	}
}

func (m *Model) infiniBandPortCounters(write bool, in, out []byte) {
	if len(in) != 272 || len(out) < 272 {
		m.resourceFailure(out, 3)
		return
	}
	p := in[16:]
	if write || p[0] != 0 || p[1] != 1 || p[2] != 0 || !allZero(p[4:]) {
		m.resourceFailure(out, 3)
		return
	}
	c := &m.ibCounters
	data := out[24:272]
	switch p[3] {
	case 0x20:
		binary.BigEndian.PutUint16(data[4:6], uint16(min(c.rxErrors.packets, 0xffff)))
		binary.BigEndian.PutUint16(data[10:12], uint16(min(c.txErrors.packets, 0xffff)))
	case 0x21:
		// Extended IB counters are in units of four data octets.
		putCounter(data, 96, c.tx.octets>>2)
		putCounter(data, 104, c.rx.octets>>2)
		putCounter(data, 112, c.tx.packets)
		putCounter(data, 120, c.rx.packets)
		putCounter(data, 144, c.tx.packets)
		putCounter(data, 160, c.rx.packets)
	default:
		m.resourceFailure(out, 2)
		return
	}
	copy(out[16:24], p[:8])
}
