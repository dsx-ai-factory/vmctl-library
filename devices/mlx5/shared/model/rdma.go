// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
	"time"

	"github.com/NVIDIA/vmctl/devices/mlx5/shared/queue"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/rc"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/roce"
)

type rdmaQP struct {
	ud                                        *udQP
	control                                   *dpa.ControlChannel
	hostEndpoint                              bool
	localRQ                                   *dmaRing
	pccTX                                     *pccTXRoute
	pacer                                     *rc.Pacer
	retryPending                              bool
	localOutbox                               *dpaSendOutbox
	localProducer                             uint16
	localPeer                                 uint32
	localCopy                                 *queue.CopyQueue
	localSend                                 *queue.SendQueue
	localReceive                              *queue.ReceiveQueue
	hostRingUMEM, hostDoorbellUMEM            uint32
	hostRingOffset, hostDoorbellOffset        uint64
	dpaOwner                                  uint16
	dpaDUMEM, dpaUAR, dpaSendCQ, dpaReceiveCQ uint32
	dpaDoorbell                               uint64
	retired                                   bool
	send                                      *rdmaSend
	issued                                    uint32
	last                                      time.Time
	retries                                   int
	adaptive                                  rc.AdaptiveRetry
	txWindow                                  rc.TransmitWindow
	window                                    rc.Window[roce.Packet]
	receive                                   rdmaReceive
	msn                                       uint32
	context                                   [232]byte
	ring                                      dmaRing
	sendOffset                                uint64
	consumer                                  uint32
	state                                     byte
}

func qpGet(c []byte, offset, width int) uint64 {
	return getField(c, wireField{Offset: offset, Width: width})
}
func qpSet(c []byte, offset, width int, v uint64) {
	setField(c, wireField{Offset: offset, Width: width}, v)
}
func (m *Model) rdmaQPCommand(op uint16, in, out []byte) error {
	if !m.initialized || len(in) < 16 || len(out) < 16 {
		m.resourceFailure(out, 3)
		return nil
	}
	id := binary.BigEndian.Uint32(in[8:12]) & 0xffffff
	if op == 0x500 {
		if m.resourceLimits["max_qp_size"] != 0 && len(in) >= 256 {
			c := in[24:256]
			if qpGet(c, 0x49, 4) > m.resourceLog("max_qp_size", 1<<15) || qpGet(c, 0x51, 4) > m.resourceLog("max_qp_size", 1<<15) {
				m.resourceFailure(out, 3)
				return nil
			}
		}
		if len(in) == 464 && in[268]&0x80 != 0 {
			if in[34]&0x80 == 0 {
				return m.hostDMAQPCreate(in, out)
			}
			return m.hostEndpointQPCreate(in, out)
		}
		if len(in) == 272 && in[268]&0x80 != 0 {
			if in[196] == 0 && in[34]&0x80 == 0 {
				return m.duplexQPCreate(in, out)
			}
			if in[34]&0x80 != 0 {
				return m.hostReceiveQPCreate(in, out)
			}
			if m.resources[resourceKey{0x802, binary.BigEndian.Uint32(in[36:])}] {
				return m.hostQPCreate(in, out, false)
			}
			return m.dpaSendQPCreate(in, out)
		}
		if len(in) < 272 {
			m.resourceFailure(out, 3)
			return nil
		}
		c := in[24:256]
		transport := qpGet(c, 8, 8)
		if transport == 2 {
			return m.createUDQP(in, out)
		}
		if transport != 0 && transport != 7 && transport != 4 {
			m.resourceFailure(out, 3)
			return nil
		}
		qp := &rdmaQP{}
		copy(qp.context[:], c)
		rqSize := uint64(0)
		if qpGet(c, 0x565, 3) == 0 {
			rqSize = uint64(1) << (qpGet(c, 0x49, 4) + qpGet(c, 0x4d, 3) + 4)
		}
		qp.sendOffset = rqSize
		shift := uint(12 + qpGet(c, 0xa3, 5))
		sqLog := uint(qpGet(c, 0x51, 4))
		if shift > 30 || sqLog > 15 {
			m.resourceFailure(out, 3)
			return nil
		}
		total := rqSize + (uint64(1) << (sqLog + 6))
		Pages := (total + (1 << shift) - 1) >> shift
		if uint64(len(in)-272) < Pages*8 {
			m.resourceFailure(out, 3)
			return nil
		}
		qp.ring = dmaRing{Pages: make([]uint64, Pages), BaseOffset: rqSize, PageShift: shift, LogSize: sqLog, LogStride: 6}
		for i := range qp.ring.Pages {
			qp.ring.Pages[i] = binary.BigEndian.Uint64(in[272+i*8:])
		}
		// Do not recycle QPNs during this model's lifetime: delayed wire
		// packets must never name a new connection after destroy/reset.
		if m.nextRDMAQP < 0x400000 {
			m.nextRDMAQP = 0x400000
		}
		if len(m.rdmaQPs) < int(m.resourceLimit("max_qp", 64)) && m.nextRDMAQP < 0xffffff {
			id = m.nextRDMAQP
			m.nextRDMAQP++
			m.rdmaQPs[id] = qp
			binary.BigEndian.PutUint32(out[8:12], id)
			return nil
		}
		m.resourceFailure(out, 0xf)
		return nil
	}
	qp := m.rdmaQPs[id]
	if qp == nil {
		m.resourceFailure(out, 5)
		return nil
	}
	if qp.ud != nil {
		return m.udQPCommand(qp, op, in, out)
	}
	if qp.dpaOwner != 0 {
		if binary.BigEndian.Uint16(in[2:]) != qp.dpaOwner || !m.userContexts[qp.dpaOwner] {
			m.resourceFailure(out, 5)
			return nil
		}
		if op >= 0x502 && op <= 0x504 {
			return m.localQPTransition(qp, in, out)
		}
		if len(in) != 16 || in[8] != 0 || !allZero(in[4:8]) || !allZero(in[12:]) {
			m.resourceFailure(out, 3)
			return nil
		}
		// Reset and error transitions need outstanding-work cancellation.
		if op != 0x501 && op != 0x50d {
			m.resourceFailure(out, 2)
			return nil
		}
		if op == 0x50d && len(out) < 272 {
			m.resourceFailure(out, 0x51)
			return nil
		}
	}
	if (op == 0x501 || op == 0x50a) && m.pccQPInUse(qp) {
		m.resourceFailure(out, 6)
		return nil
	}
	switch op {
	case 0x501:
		if m.introspectionCopy == qp {
			m.releaseIntrospectionCopy()
		}
		m.removePCCFlow(id, qp)
		m.cancelDPASend(id, qp)
		delete(m.rdmaQPs, id)
	case 0x50a:
		if m.introspectionCopy == qp {
			m.releaseIntrospectionCopy()
		}
		m.removePCCFlow(id, qp)
		if qp.state >= 2 {
			qp.retired = true
		}
		qp.state = 0
		qp.consumer = 0
		qp.issued = 0
		qp.last = time.Time{}
		qp.retries = 0
		qp.adaptive = rc.AdaptiveRetry{}
		qp.txWindow = rc.TransmitWindow{}
		qp.window.Reset(0)
		qp.send = nil
		qp.receive = rdmaReceive{}
		qp.msn = 0
	case 0x50b:
		qp.state = 6
		qp.window.Reset(qp.window.Next)
		qp.receive = rdmaReceive{}
	case 0x50d:
		copy(out[16:], qp.context[:])
		if len(out) > 16 {
			qpSet(out[16:], 0, 4, uint64(qp.state))
		}
	case 0x502, 0x503, 0x504:
		if len(in) < 256 || byte(op-0x502) != qp.state || qp.retired {
			m.resourceFailure(out, 4)
			return nil
		}
		priorContext := qp.context
		c := in[24:256]
		switch op {
		case 0x502:
			for _, f := range [][2]int{{0x28, 24}, {0x490, 3}} {
				qpSet(qp.context[:], f[0], f[1], qpGet(c, f[0], f[1]))
			}
		case 0x503:
			copy(qp.context[24:68], c[24:68])
			for _, f := range [][2]int{{0x40, 3}, {0xa8, 24}, {0x4a8, 24}, {0x490, 3}} {
				qpSet(qp.context[:], f[0], f[1], qpGet(c, f[0], f[1]))
			}
		case 0x504:
			qpSet(qp.context[:], 0x3c8, 24, qpGet(c, 0x3c8, 24))
		}
		if op == 0x503 {
			qp.window.Reset(uint32(qpGet(qp.context[:], 0x4a8, 24)))
		}
		qp.state++
		if op == 0x504 {
			if err := m.bindPCCNetworkFlow(id); err != nil {
				qp.state--
				qp.context = priorContext
				m.resourceFailure(out, 6)
				return nil
			}
		}
	default:
		m.resourceFailure(out, 2)
	}
	return nil
}
