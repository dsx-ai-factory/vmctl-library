// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/binary"

	"github.com/NVIDIA/vmctl/devices/mlx5/shared/limits"
)

type cvlanPolicy struct {
	insert, strip bool
	tci           uint16
}

func (p cvlanPolicy) encode(ctx []byte) {
	if p.strip {
		ctx[0] |= 8
	}
	if p.insert {
		ctx[0] |= 1
	}
	binary.BigEndian.PutUint16(ctx[10:12], p.tci)
}
func (m *Model) modifyHostCVLAN(port uint16, in, out []byte) error {
	mask := binary.BigEndian.Uint32(in[12:16])
	if port != hostVport || binary.BigEndian.Uint16(in[2:4]) != 0 || mask == 0 || mask & ^uint32(0xa) != 0 {
		out[0] = 3
		return nil
	}
	ctx := in[16:]
	var selected [256]byte
	next := m.hostCVLAN
	if mask&2 != 0 {
		selected[0] |= ctx[0] & 8
		next.strip = ctx[0]&8 != 0
	}
	if mask&8 != 0 {
		mode := ctx[0] & 3
		tci := binary.BigEndian.Uint16(ctx[10:12])
		if mode > 1 || tci&0xfff == 0xfff || mode == 0 && tci != 0 {
			out[0] = 3
			return nil
		}
		selected[0] |= mode
		copy(selected[10:12], ctx[10:12])
		next.insert, next.tci = mode == 1, tci
	}
	if !bytes.Equal(ctx, selected[:]) {
		out[0] = 3
		return nil
	}
	m.hostCVLAN = next
	return nil
}

// A single outer 802.1Q tag is supported. Active policy fails closed for
// truncated VLAN headers and S-tag/nested-tag packets; QinQ is not advertised.
func cvlanFrame(frame []byte) (tagged, valid bool) {
	if len(frame) < 14 || len(frame) > limits.MaxFrame {
		return false, false
	}
	ether := binary.BigEndian.Uint16(frame[12:14])
	if ether == 0x88a8 {
		return false, false
	}
	if ether != 0x8100 {
		return false, true
	}
	if len(frame) < 18 {
		return false, false
	}
	inner := binary.BigEndian.Uint16(frame[16:18])
	return true, inner != 0x8100 && inner != 0x88a8
}
func (p cvlanPolicy) transmit(frame []byte) ([]byte, bool) {
	if !p.insert {
		return frame, true
	}
	tagged, valid := cvlanFrame(frame)
	if !valid {
		return nil, false
	}
	if tagged {
		return frame, true
	}
	if len(frame)+4 > limits.MaxFrame {
		return nil, false
	}
	out := make([]byte, len(frame)+4)
	copy(out, frame[:12])
	out[12], out[13] = 0x81, 0
	// Firmware orders CFI, PCP, VID; Ethernet orders PCP, DEI/CFI, VID.
	wireTCI := (p.tci&0x7000)<<1 | (p.tci&0x8000)>>3 | p.tci&0x0fff
	binary.BigEndian.PutUint16(out[14:16], wireTCI)
	copy(out[16:], frame[12:])
	return out, true
}
func (p cvlanPolicy) receive(frame []byte) ([]byte, bool) {
	if !p.strip {
		return frame, true
	}
	tagged, valid := cvlanFrame(frame)
	if !valid {
		return nil, false
	}
	if !tagged {
		return frame, true
	}
	out := make([]byte, len(frame)-4)
	copy(out, frame[:12])
	copy(out[12:], frame[16:])
	return out, true
}
