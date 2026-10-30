// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"bytes"
	"encoding/binary"
	"fmt"

	"github.com/nvidia-dev/vmctl/devices/mlx5/ib/management"
)

const (
	ibClassPerformance   = 4
	ibPMAClassPortInfo   = 0x0001
	ibPMAPortCounters    = 0x0012
	ibPMAPortCountersExt = 0x001d
)

// handleInfiniBandPMA services read-only performance MADs via MAD_IFC. Layouts
// follow Linux v7.0 include/rdma/ib_pma.h and ib_mad.h. This path preserves the
// wire header, unlike mlx5_ib's software counter helper used by local sysfs.
func (m *Model) handleInfiniBandPMA(request []byte) ([]byte, error) {
	if len(request) != management.MADSize || request[1] != ibClassPerformance {
		return nil, ibFailure("Invalid InfiniBand performance MAD framing", nil)
	}
	if request[3]&0x80 != 0 {
		return nil, ibFailure("InfiniBand performance agent received a response", nil)
	}
	reply := bytes.Clone(request)
	reply[3] = management.MethodGetResponse
	clear(reply[24:])
	reject := func(status uint16, reason string) ([]byte, error) {
		binary.BigEndian.PutUint16(reply[4:6], status)
		return reply, &management.ProtocolError{Status: status, Cause: ibFailure(reason,
			fmt.Errorf("method %#x attribute %#x modifier %#x", request[3], binary.BigEndian.Uint16(request[16:18]), binary.BigEndian.Uint32(request[20:24])))}
	}
	if request[0] != 1 || request[2] != 1 {
		return reject(management.StatusBadVersion, "Unsupported InfiniBand performance MAD version")
	}
	if request[3] != management.MethodGet {
		return reject(management.StatusUnsupportedMethod, "InfiniBand performance counters are read-only")
	}
	if !allZero(request[4:8]) || !allZero(request[18:64]) {
		return reject(management.StatusInvalidField, "Invalid InfiniBand performance MAD header")
	}
	attribute := binary.BigEndian.Uint16(request[16:18])
	data := reply[64:]
	if attribute == ibPMAClassPortInfo {
		data[0], data[1] = 1, 1
		binary.BigEndian.PutUint16(data[2:4], 1<<9) // EXT_WIDTH, including unicast/multicast.
		binary.BigEndian.PutUint32(data[4:8], 18)   // Response-time exponent; no cap_mask2.
		return reply, nil
	}
	if attribute != ibPMAPortCounters && attribute != ibPMAPortCountersExt {
		return reject(management.StatusUnsupportedAttr, "Unsupported InfiniBand performance attribute")
	}
	if request[64] != 0 || request[65] != 1 {
		return reject(management.StatusInvalidField, "InfiniBand performance counters require port one")
	}
	data[1] = 1
	copy(data[2:4], request[66:68])
	c := &m.ibCounters
	if attribute == ibPMAPortCounters {
		binary.BigEndian.PutUint16(data[8:10], uint16(min(c.rxErrors.packets, 0xffff)))
		binary.BigEndian.PutUint16(data[14:16], uint16(min(c.txErrors.packets, 0xffff)))
		for i, value := range []uint64{c.tx.octets >> 2, c.rx.octets >> 2, c.tx.packets, c.rx.packets} {
			binary.BigEndian.PutUint32(data[24+i*4:28+i*4], uint32(min(value, 0xffffffff)))
		}
	} else {
		for i, value := range []uint64{c.tx.octets >> 2, c.rx.octets >> 2, c.tx.packets, c.rx.packets, c.tx.packets, c.rx.packets} {
			binary.BigEndian.PutUint64(data[8+i*8:16+i*8], value)
		}
		// This profile has no multicast transport; its packet totals are zero.
	}
	return reply, nil
}
