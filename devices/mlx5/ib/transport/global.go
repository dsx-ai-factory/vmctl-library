// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package transport

import (
	"encoding/binary"
	"fmt"
)

// GlobalRoute carries an IB GRH. ServiceLevel is the LRH service level and
// remains meaningful for routes without a GRH. This profile supports unicast
// GIDs on the local port or its authenticated point-to-point peer.
type GlobalRoute struct {
	Present                              bool
	SourceGID, DestinationGID            [16]byte
	FlowLabel                            uint32
	TrafficClass, HopLimit, ServiceLevel uint8
}

func (r GlobalRoute) Validate() error {
	if r.ServiceLevel > 15 {
		return failure(0, "invalid InfiniBand service level", fmt.Errorf("service level %d", r.ServiceLevel))
	}
	if !r.Present {
		return nil
	}
	if r.SourceGID == [16]byte{} || r.DestinationGID == [16]byte{} || r.SourceGID[0] == 0xff || r.DestinationGID[0] == 0xff || r.FlowLabel > 0xfffff {
		return failure(0, "invalid InfiniBand unicast global route", fmt.Errorf("source GID %x destination GID %x flow label %#x hop limit %d", r.SourceGID, r.DestinationGID, r.FlowLabel, r.HopLimit))
	}
	return nil
}

// grh encodes the stock 40-byte IB global routing header. Payload length
// includes BTH, transport headers, padding and the conceptual four-byte ICRC;
// this virtual cable omits the ICRC bytes themselves.
func (p Packet) grh(payloadLength int) [40]byte {
	var b [40]byte
	binary.BigEndian.PutUint32(b[:4], 6<<28|uint32(p.Route.TrafficClass)<<20|p.Route.FlowLabel)
	binary.BigEndian.PutUint16(b[4:6], uint16(payloadLength+4))
	b[6], b[7] = 0x1b, p.Route.HopLimit // IB next header: BTH.
	copy(b[8:24], p.Route.SourceGID[:])
	copy(b[24:40], p.Route.DestinationGID[:])
	return b
}

func (e *Engine) scatterUD(q *queuePair, r ReceiveRequest, p Packet) error {
	if !r.ReserveGRH {
		return e.scatter(q, r.SGEs, 0, p.Payload)
	}
	if !p.Route.Present {
		// Native verbs reserves the prefix but does not define its contents
		// when IBV_WC_GRH is absent.
		return e.scatter(q, r.SGEs, 40, p.Payload)
	}
	grh := p.grh(12 + 8 + len(p.Payload) + (-len(p.Payload) & 3))
	data := make([]byte, 40+len(p.Payload))
	copy(data, grh[:])
	copy(data[40:], p.Payload)
	// A single scatter validates every touched segment before the first DMA,
	// including when the GRH and payload span different memory registrations.
	return e.scatter(q, r.SGEs, 0, data)
}
