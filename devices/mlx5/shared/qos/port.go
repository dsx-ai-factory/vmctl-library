// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

// Package qos models the configuration registers of one Ethernet port. It owns
// no DMA, capability policy or packet scheduler. Adapters authorize a port owner.
package qos

import (
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/protocol"
)

const (
	ROCEACCL   uint16 = 0x402c
	QPTS       uint16 = 0x4002
	QETCR      uint16 = 0x4005
	QTCT       uint16 = 0x400a
	QPDPM      uint16 = 0x4013
	QCAM       uint16 = 0x4019
	PFCC       uint16 = 0x5007
	PPTB       uint16 = 0x500b
	PBMC       uint16 = 0x500c
	PCAM       uint16 = 0x507f
	CellBytes         = 128
	TotalCells        = 65535
)

type Buffer struct {
	Lossy, EPSB     bool
	Size, Xoff, Xon uint16
}
type TrafficClass struct {
	Group, Bandwidth, RateUnit byte
	Rate                       uint16
}
type Port struct {
	// PIPG admin changes latch into operational state on physical link negotiation.
	IPGAdmin, IPGOperational byte
	// RPEnabled and NPEnabled store per-priority congestion-control policy.
	// Execution and notification generation remain adapter responsibilities.
	RPEnabled, NPEnabled byte
	// CNPDSCP is configuration only; no CNP generator is modeled.
	CNPDSCP byte
	// CCPerPlane records only the requested acceleration configuration.
	// No congestion algorithm or packet-processing support is implied.
	CCPerPlane bool
	// AdaptiveRoutingForce stores the requested QP policy only.
	// Adaptive packet routing is not modeled.
	AdaptiveRoutingForce bool
	// CCProbeMPMode stores configuration only; probe admission is not modeled.
	CCProbeMPMode              byte
	AdaptiveRetransmission     bool
	TxWindow                   bool
	Buffers                    [10]Buffer
	PriorityBuffer, PriorityTC [8]byte
	Classes                    [8]TrafficClass
	DSCP                       [64]byte
	Trust                      byte
	PauseTX, PauseRX           bool
	PFCTX, PFCRX               byte
	GlobalRateUnit, GlobalRate byte
	XoffTimer, XoffRefresh     uint16
	Fullness                   byte
}

func NewPort() Port {
	p := Port{Trust: 1, IPGAdmin: 3, IPGOperational: 3}
	for i := range p.Buffers {
		p.Buffers[i] = Buffer{Lossy: true, Size: 4096}
		if i >= 8 {
			p.Buffers[i].Size = 1024
		}
	}
	for i := range p.PriorityBuffer {
		p.PriorityBuffer[i] = byte(i)
		p.PriorityTC[i] = byte(i)
		p.Classes[i] = TrafficClass{Group: 7, Bandwidth: 100}
	}
	return p
}
func RegisterSize(id uint16) int {
	switch id {
	case ROCEACCL:
		return 128
	case PCAM:
		return 80
	case QCAM:
		return 72
	case PIPG, QPTS, QTCT:
		return 8
	case QPDPM:
		return 132
	case QETCR:
		return 80
	case PFCC:
		return 32
	case PPTB:
		return 12
	case PBMC:
		return 108
	}
	return 0
}

type field struct{ at, width int }

func get(b []byte, at, width int) uint64 {
	return protocol.GetField(b, protocol.Field{Offset: at, Width: width})
}
func put(b []byte, at, width int, v uint64) {
	protocol.SetField(b, protocol.Field{Offset: at, Width: width}, v)
}
func valid(b []byte, fs ...field) bool {
	mask := make([]byte, len(b))
	for _, f := range fs {
		put(mask, f.at, f.width, ^uint64(0))
	}
	for i, v := range b {
		if v & ^mask[i] != 0 {
			return false
		}
	}
	return true
}
func boolByte(b bool) uint64 {
	if b {
		return 1
	}
	return 0
}

// Access validates the whole request and a candidate state before publishing.
// Status is the mlx5 mailbox status (0 success, 3 bad parameter).
func (p *Port) Access(id uint16, write bool, in, out []byte) byte {
	n := RegisterSize(id)
	if n == 0 || len(in) != n || len(out) != n {
		return 3
	}
	if id == PIPG {
		return p.pipg(write, in, out)
	}
	next := *p
	if id == ROCEACCL {
		return p.acceleration(write, in, out)
	}
	if id == PCAM || id == QCAM {
		if write || !valid(in, field{8, 8}, field{24, 8}) || in[1] != 0 || in[3] != 0 {
			return 3
		}
		clear(out)
		if id == PCAM {
			put(out, 64+104, 1, 1) // PIPG register.
			put(out, 320+35, 1, 1) // PIPG operational value and capability index.
			put(out, 64+115, 1, 1)
			put(out, 64+116, 1, 1)
		} else {
			put(out, 64+108, 1, 1)
			put(out, 64+125, 1, 1)
		}
		return 0
	}
	// QETCR/QTCT Linux write helpers use port 0 as the implicit single port.
	if in[1] != 1 && !((id == QETCR || id == QTCT) && in[1] == 0) {
		return 3
	}
	switch id {
	case QPTS:
		if !valid(in, field{8, 8}, field{61, 3}) {
			return 3
		}
		if write {
			v := byte(get(in, 61, 3))
			if v != 1 && v != 2 {
				return 3
			}
			next.Trust = v
		}
	case QPDPM:
		fs := []field{{8, 8}}
		for i := 0; i < 64; i++ {
			fs = append(fs, field{32 + i*16, 1}, field{44 + i*16, 4})
		}
		if !valid(in, fs...) {
			return 3
		}
		for i := 0; i < 64; i++ {
			v := byte(get(in, 44+i*16, 4))
			if v > 7 {
				return 3
			}
			if write && get(in, 32+i*16, 1) != 0 {
				next.DSCP[i] = v
			}
		}
	case QTCT:
		if !valid(in, field{8, 8}, field{29, 3}, field{61, 3}) {
			return 3
		}
		if write {
			next.PriorityTC[get(in, 29, 3)] = byte(get(in, 61, 3))
		}
	case QETCR:
		fs := []field{{8, 8}, {64 + 8*64 + 2, 1}, {64 + 8*64 + 44, 4}, {64 + 8*64 + 56, 8}}
		for i := 0; i < 8; i++ {
			a := 64 + i*64
			fs = append(fs, field{a, 3}, field{a + 12, 4}, field{a + 25, 7}, field{a + 44, 4}, field{a + 48, 16})
		}
		if !valid(in, fs...) {
			return 3
		}
		for i := 0; i < 8; i++ {
			a := 64 + i*64
			group, bw, unit, rate := get(in, a+12, 4), get(in, a+25, 7), get(in, a+44, 4), get(in, a+48, 16)
			if group > 7 || bw > 100 || (unit != 0 && unit != 3 && unit != 4) || rate > 255 || unit == 0 && rate != 0 {
				return 3
			}
			if write {
				if get(in, a, 1) != 0 {
					next.Classes[i].Group = byte(group)
				}
				if get(in, a+1, 1) != 0 {
					next.Classes[i].Bandwidth = byte(bw)
				}
				if get(in, a+2, 1) != 0 {
					next.Classes[i].RateUnit = byte(unit)
					next.Classes[i].Rate = uint16(rate)
				}
			}
		}
		a := 64 + 8*64
		unit, rate := get(in, a+44, 4), get(in, a+56, 8)
		if (unit != 0 && unit != 3 && unit != 4) || unit == 0 && rate != 0 {
			return 3
		}
		if write && get(in, a+2, 1) != 0 {
			next.GlobalRateUnit = byte(unit)
			next.GlobalRate = byte(rate)
		}
	case PFCC:
		// Ownership, autonegotiation/stall/cable controls are not advertised. Pause
		// updates honor independent mask_n bits and per-priority PFC masks.
		if !valid(in, field{8, 8}, field{27, 1}, field{40, 8}, field{56, 8}, field{64, 3}, field{72, 8}, field{96, 3}, field{104, 8}) {
			return 3
		}
		if get(in, 65, 1) != 0 || get(in, 97, 1) != 0 {
			return 3
		}
		if write {
			if get(in, 66, 1) == 0 {
				next.PauseTX = get(in, 64, 1) != 0
			}
			if get(in, 98, 1) == 0 {
				next.PauseRX = get(in, 96, 1) != 0
			}
			tx, rx := byte(get(in, 40, 8)), byte(get(in, 56, 8))
			next.PFCTX = (next.PFCTX & ^tx) | (byte(get(in, 72, 8)) & tx)
			next.PFCRX = (next.PFCRX & ^rx) | (byte(get(in, 104, 8)) & rx)
		}
	case PPTB:
		if !valid(in, field{8, 8}, field{22, 2}, field{24, 8}, field{32, 32}, field{88, 8}) {
			return 3
		}
		mapping := binary.BigEndian.Uint32(in[4:8])
		for i := 0; i < 8; i++ {
			v := byte(mapping >> uint(4*i) & 15)
			if v > 7 {
				return 3
			}
			if write && in[3]&(1<<uint(i)) != 0 {
				next.PriorityBuffer[i] = v
			}
		}
		if write && (get(in, 22, 2) != 0 || in[11] != 0) {
			return 3
		} // no control/untagged-buffer remap
	case PBMC:
		fs := []field{{8, 8}, {32, 32}, {73, 7}, {80, 16}}
		for i := 0; i < 10; i++ {
			a := 96 + i*64
			fs = append(fs, field{a + 6, 2}, field{a + 16, 48})
		}
		if !valid(in, fs...) {
			return 3
		}
		total := get(in, 80, 16)
		if total != 0 && total != TotalCells {
			return 3
		}
		if write {
			next.XoffTimer = uint16(get(in, 32, 16))
			next.XoffRefresh = uint16(get(in, 48, 16))
			next.Fullness = byte(get(in, 73, 7))
			var used uint32
			for i := 0; i < 10; i++ {
				a := 96 + i*64
				b := Buffer{Lossy: get(in, a+6, 1) != 0, EPSB: get(in, a+7, 1) != 0, Size: uint16(get(in, a+16, 16)), Xoff: uint16(get(in, a+32, 16)), Xon: uint16(get(in, a+48, 16))}
				if i >= 8 && b != p.Buffers[i] {
					return 3
				}
				if b.EPSB || b.Xon > b.Xoff || b.Xoff > b.Size {
					return 3
				}
				if !b.Lossy && b.Size != 0 && (b.Xon == 0 || b.Xoff == b.Size) {
					return 3
				}
				used += uint32(b.Size)
				next.Buffers[i] = b
			}
			if used > TotalCells {
				return 3
			}
		}
	default:
		return 3
	}
	if write {
		*p = next
	}
	clear(out)
	out[1] = 1
	switch id {
	case QPTS:
		put(out, 61, 3, uint64(p.Trust))
	case QPDPM:
		for i, v := range p.DSCP {
			put(out, 44+i*16, 4, uint64(v))
		}
	case QTCT:
		put(out, 29, 3, get(in, 29, 3))
		put(out, 61, 3, uint64(p.PriorityTC[get(in, 29, 3)]))
	case QETCR:
		for i, c := range p.Classes {
			a := 64 + i*64
			put(out, a+12, 4, uint64(c.Group))
			put(out, a+25, 7, uint64(c.Bandwidth))
			put(out, a+44, 4, uint64(c.RateUnit))
			put(out, a+48, 16, uint64(c.Rate))
		}
		put(out, 64+8*64+44, 4, uint64(p.GlobalRateUnit))
		put(out, 64+8*64+56, 8, uint64(p.GlobalRate))
	case PFCC:
		put(out, 64, 1, boolByte(p.PauseTX))
		put(out, 96, 1, boolByte(p.PauseRX))
		put(out, 72, 8, uint64(p.PFCTX))
		put(out, 104, 8, uint64(p.PFCRX))
	case PPTB:
		for i, v := range p.PriorityBuffer {
			put(out, 32, 32, get(out, 32, 32)|uint64(v)<<uint(4*i))
		}
	case PBMC:
		put(out, 32, 16, uint64(p.XoffTimer))
		put(out, 48, 16, uint64(p.XoffRefresh))
		put(out, 73, 7, uint64(p.Fullness))
		put(out, 80, 16, TotalCells)
		for i, b := range p.Buffers {
			a := 96 + i*64
			put(out, a+6, 1, boolByte(b.Lossy))
			put(out, a+7, 1, boolByte(b.EPSB))
			put(out, a+16, 16, uint64(b.Size))
			put(out, a+32, 16, uint64(b.Xoff))
			put(out, a+48, 16, uint64(b.Xon))
		}
	}
	return 0
}
