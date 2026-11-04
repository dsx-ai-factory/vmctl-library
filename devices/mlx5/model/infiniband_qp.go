// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"encoding/binary"
	"errors"
	"fmt"
	"time"

	"github.com/nvidia-dev/vmctl/devices/mlx5/ib/transport"
	"github.com/nvidia-dev/vmctl/internal/diagnostic"
)

const infiniBandMaxQPs = infiniBandMaxResources - 1 // One QP is reserved for kernel UMR.

// qpc/ads field offsets from Linux v6.12 include/linux/mlx5/mlx5_ifc.h.
var ibQPFields = map[string]wireField{
	"state": {0, 4}, "st": {8, 8}, "pd": {0x28, 24}, "mtu": {0x40, 3},
	"log_rq_size": {0x49, 4}, "log_rq_stride": {0x4d, 3}, "no_sq": {0x50, 1},
	"log_sq_size": {0x51, 4}, "uar": {0x68, 24}, "log_page_size": {0xa3, 5},
	"remote_qpn": {0xa8, 24}, "pkey_index": {0xd0, 16}, "grh": {0xe8, 1},
	"rlid": {0xf0, 16}, "ack_timeout": {0x100, 5}, "port": {0x1e8, 8},
	"sgid_index": {0x108, 8}, "hop_limit": {0x118, 8}, "traffic_class": {0x124, 8},
	"flow_label": {0x12c, 20}, "rgid_hi": {0x140, 64}, "rgid_lo": {0x180, 64}, "sl": {0x1e4, 4},
	"log_sra_max": {0x388, 3}, "log_rra_max": {0x488, 3}, "atomic_mode": {0x48c, 4},
	"retry": {0x38d, 3}, "rnr_retry": {0x390, 3}, "send_psn": {0x3c8, 24},
	"send_cq": {0x3e8, 24}, "source_qpn": {0x408, 24},
	"rre": {0x490, 1}, "rwe": {0x491, 1}, "rae": {0x492, 1},
	"page_offset": {0x494, 6}, "rnr_timeout": {0x4a3, 5}, "recv_psn": {0x4a8, 24},
	"recv_cq": {0x4e8, 24}, "doorbell": {0x500, 64}, "qkey": {0x540, 32},
	"rq_type": {0x565, 3}, "db_umem": {0x683, 1},
}

var ibPrimaryPathFields = []string{"rlid", "pkey_index", "port", "grh", "sgid_index", "hop_limit", "traffic_class", "flow_label", "rgid_hi", "rgid_lo", "sl"}

func ibGet(c []byte, name string) uint64        { return getField(c, ibQPFields[name]) }
func ibSet(c []byte, name string, value uint64) { setField(c, ibQPFields[name], value) }

type infiniBandQP struct {
	context                       [232]byte
	owner                         uint16
	sq, rq                        dmaRing
	sendConsumer, receiveConsumer uint32
	sendActive                    bool
	noSQ                          bool
	noRQ                          bool
	config                        transport.QPConfig
}

func (m *Model) infiniBandQPCommand(op uint16, in, out []byte) error {
	if len(in) < 16 || len(out) < 16 {
		m.resourceFailure(out, 0x50)
		return nil
	}
	if !m.initialized {
		m.resourceFailure(out, 4)
		return nil
	}
	uid := binary.BigEndian.Uint16(in[2:4])
	if !allZero(in[4:8]) || in[8] != 0 || !allZero(in[12:16]) || uid != 0 && !m.userContexts[uid] {
		m.resourceFailure(out, 3)
		return nil
	}
	if op == 0x500 {
		if err := m.createInfiniBandQP(in, out, uid); err != nil {
			status := byte(3)
			if errors.Is(err, transport.ErrCapacity) {
				status = 8 // MLX5_CMD_STAT_LIM_ERR; Linux reports ENOMEM.
			}
			m.rejectInfiniBand(out, status, err)
		}
		return nil
	}
	id := binary.BigEndian.Uint32(in[8:12])
	q := m.ib.qps[id]
	// Linux mlx5_core_qp_query() leaves UID zero even for user-owned QPs
	// (v7.0 drivers/infiniband/hw/mlx5/qpc.c). Only this read-only command
	// permits the kernel UID; every mutation still requires the owning UID.
	kernelQuery := op == 0x50b && uid == 0
	if q == nil || q.owner != uid && !kernelQuery {
		m.resourceFailure(out, 5)
		return nil
	}
	switch op {
	case 0x501:
		if len(in) != 16 {
			m.resourceFailure(out, 0x50)
			return nil
		}
		if err := m.ib.sessions.canAdvance(); err != nil {
			m.rejectInfiniBand(out, 6, err)
			return nil
		}
		if err := m.ib.engine.DestroyQP(id); err != nil {
			m.rejectInfiniBand(out, 6, err)
			return nil
		}
		delete(m.ib.qps, id)
		m.advanceInfiniBandSession(id, false)
		delete(m.objects, resourceKey{0x500, id})
	case 0x50b:
		if len(in) != 16 || len(out) < 272 {
			m.resourceFailure(out, 0x51)
			return nil
		}
		copy(out[24:256], q.context[:])
		current, err := m.ib.engine.QP(id)
		if err != nil {
			return err
		}
		state := uint64(current.State)
		if current.State == transport.Error {
			state = 6
		}
		ibSet(out[24:256], "state", state)
		ibSet(out[24:256], "send_psn", uint64(current.SendPSN))
		ibSet(out[24:256], "recv_psn", uint64(current.ReceivePSN))
	default:
		if err := m.modifyInfiniBandQP(op, in, q); err != nil {
			m.rejectInfiniBand(out, 3, err)
		}
	}
	return nil
}

func (m *Model) createInfiniBandQP(in, out []byte, uid uint16) error {
	if len(in) < 280 || !allZero(in[8:24]) || !allZero(in[256:272]) {
		return ibFailure("invalid InfiniBand CREATE_QP header or memory mode", nil)
	}
	c := in[24:256]
	st := ibGet(c, "st")
	if st != 0 && st != 1 && st != 2 && st != 7 && st != 8 {
		return ibFailure("unsupported InfiniBand QP transport", fmt.Errorf("transport %d", st))
	}
	if ibGet(c, "state") != 0 || ibGet(c, "rq_type") != 0 && ibGet(c, "rq_type") != 3 || ibGet(c, "db_umem") != 0 || ibGet(c, "rae") != 0 || getField(c, wireField{0x20, 1}) != 0 {
		return ibFailure("unsupported InfiniBand QP creation attributes", nil)
	}
	pd, uar := uint32(ibGet(c, "pd")), uint32(ibGet(c, "uar"))
	for _, key := range []resourceKey{{0x800, pd}, {0x802, uar}} {
		if !m.resources[key] || m.resourceOwners[key] != uid {
			return ibFailure("InfiniBand QP resource ownership mismatch", fmt.Errorf("kind %#x id %d owner %d", key.kind, key.id, uid))
		}
	}
	sendCQ, recvCQ := uint32(ibGet(c, "send_cq")), uint32(ibGet(c, "recv_cq"))
	for _, id := range []uint32{sendCQ, recvCQ} {
		if m.cqs[id] == nil || m.cqs[id].owner != uid {
			return ibFailure("InfiniBand QP completion queue ownership mismatch", fmt.Errorf("CQ %d owner %d", id, uid))
		}
	}
	if len(m.ib.qps) >= infiniBandMaxQPs {
		return &diagnostic.Error{Code: diagnostic.CodeUnavailable, Summary: "InfiniBand QP capacity is exhausted",
			Fields: []diagnostic.Field{
				{Label: "maximum queue pairs", Value: fmt.Sprint(infiniBandMaxQPs)},
				{Label: "allocated queue pairs", Value: fmt.Sprint(len(m.ib.qps))},
				{Label: "user context", Value: fmt.Sprint(uid)},
			}, Cause: transport.ErrCapacity}
	}
	q := &infiniBandQP{owner: uid, noSQ: ibGet(c, "no_sq") != 0, noRQ: ibGet(c, "rq_type") == 3}
	copy(q.context[:], c)
	if err := q.configureRings(in[272:]); err != nil {
		return err
	}
	id := m.ib.nextQP
	if st == 7 {
		id = 0
	} else if st == 8 {
		id = 1
	}
	if id >= kernelUMRQPBase || m.ib.qps[id] != nil {
		return ibFailure("InfiniBand QP identifier unavailable", fmt.Errorf("QP %d", id))
	}
	qpType := transport.RC
	if st == 1 {
		qpType = transport.UC
	} else if st != 0 {
		qpType = transport.UD
	}
	q.config = transport.QPConfig{QPN: id, Type: qpType, PD: pd, State: transport.Reset, MTU: 256, PKey: 0xffff, Timeout: 100 * time.Millisecond}
	if err := m.ib.sessions.canAdvance(); err != nil {
		return err
	}
	if err := m.ib.engine.CreateQP(q.config); err != nil {
		return err
	}
	if id >= 2 {
		m.ib.nextQP = id + 1
	}
	m.ib.qps[id] = q
	m.advanceInfiniBandSession(id, true)
	// Generic resource cleanup continues to enforce PD/UAR/CQ dependencies.
	ctx := make([]byte, 240)
	set(ctx, "sqc", "cqn", uint64(sendCQ))
	set(ctx[48:], "wq", "pd", uint64(pd))
	set(ctx[48:], "wq", "uar_page", uint64(uar))
	m.objects[resourceKey{0x500, id}] = &nicObject{owner: uid, context: ctx, reservedPD: pd, reservedCQ: sendCQ, reservedReceiveCQ: recvCQ}
	binary.BigEndian.PutUint32(out[8:12], id)
	return nil
}

func (q *infiniBandQP) configureRings(pas []byte) error {
	c := q.context[:]
	logPage, logRQ, logSQ, stride := uint(ibGet(c, "log_page_size")), uint(ibGet(c, "log_rq_size")), uint(ibGet(c, "log_sq_size")), uint(ibGet(c, "log_rq_stride"))+4
	if logPage > 18 || logRQ > 12 || logSQ > 12 || stride > 7 || ibGet(c, "doorbell")&7 != 0 {
		return ibFailure("InfiniBand QP ring geometry is outside supported limits", nil)
	}
	pageSize := uint64(1) << (12 + logPage)
	base := ibGet(c, "page_offset") * (pageSize / 64)
	rqBytes := uint64(1) << (logRQ + stride)
	if q.noRQ {
		rqBytes = 0
	}
	sqBytes := uint64(0)
	if !q.noSQ {
		sqBytes = uint64(1) << (logSQ + 6)
	}
	count := (base + rqBytes + sqBytes + pageSize - 1) / pageSize
	if uint64(len(pas)) != count*8 {
		return ibFailure("InfiniBand QP page list has the wrong length", fmt.Errorf("got %d expected %d", len(pas), count*8))
	}
	pages := make([]uint64, count)
	for i := range pages {
		p := binary.BigEndian.Uint64(pas[i*8:])
		if p == 0 || p&(pageSize-1) != 0 || p > ^uint64(0)-pageSize+1 {
			return ibFailure("invalid InfiniBand QP DMA page", fmt.Errorf("index %d address %#x", i, p))
		}
		pages[i] = p
	}
	q.rq = dmaRing{pages: pages, baseOffset: base, pageShift: 12 + logPage, logSize: logRQ, logStride: stride}
	q.sq = dmaRing{pages: pages, baseOffset: base + rqBytes, pageShift: 12 + logPage, logSize: logSQ, logStride: 6}
	return nil
}

func (m *Model) modifyInfiniBandQP(op uint16, in []byte, q *infiniBandQP) error {
	next := q.config
	ctx := q.context
	if op == 0x50a || op == 0x507 {
		if len(in) != 16 {
			return ibFailure("invalid InfiniBand reset/error request size", nil)
		}
		next.State = transport.Reset
		if op == 0x507 {
			next.State = transport.Error
		}
	} else {
		if len(in) != 272 {
			return ibFailure("invalid InfiniBand MODIFY_QP size", nil)
		}
		c := in[24:256]
		mask := binary.BigEndian.Uint32(in[16:20])
		const allowed = uint32(1<<1 | 1<<2 | 1<<3 | 1<<4 | 1<<5 | 1<<6 | 1<<7 | 1<<8 | 1<<9 | 1<<10 | 1<<12 | 1<<13 | 1<<14 | 1<<16 | 1<<25)
		if mask & ^allowed != 0 || ibGet(c, "port") > 1 || ibGet(c, "log_sra_max") > 4 || ibGet(c, "log_rra_max") > 4 || ibGet(c, "atomic_mode") > 1 {
			return ibFailure("unsupported InfiniBand QP modification attributes", nil)
		}
		var mandatory []string
		switch op {
		case 0x502:
			if next.State != transport.Reset {
				return ibFailure("InfiniBand QP must be RESET before INIT", nil)
			}
			next.State = transport.Init
			mandatory = []string{"pkey_index", "port", "rre", "rwe", "rae", "atomic_mode", "qkey"}
			if ibGet(c, "mtu") != 0 {
				mandatory = append(mandatory, "mtu")
			}
		case 0x503:
			if next.State != transport.Init {
				return ibFailure("InfiniBand QP must be INIT before RTR", nil)
			}
			next.State = transport.RTR
			mandatory = []string{"remote_qpn", "recv_psn", "rnr_timeout", "log_rra_max"}
			if next.Type != transport.UD {
				// The primary path is mandatory for INIT->RTR. Linux does not
				// set the optional path-update bit on this transition.
				mandatory = append(mandatory, ibPrimaryPathFields...)
			}
			if ibGet(c, "mtu") != 0 {
				mandatory = append(mandatory, "mtu")
			}
		case 0x504:
			if next.State != transport.RTR {
				return ibFailure("InfiniBand QP must be RTR before RTS", nil)
			}
			next.State = transport.RTS
			mandatory = []string{"send_psn", "retry", "rnr_retry", "ack_timeout", "log_sra_max"}
		case 0x505:
			if next.State != transport.RTS {
				return ibFailure("InfiniBand QP is not RTS", nil)
			}
		case 0x50e:
			if next.State != transport.Init {
				return ibFailure("InfiniBand QP is not INIT", nil)
			}
		default:
			return ibFailure("unsupported InfiniBand QP transition", fmt.Errorf("opcode %#x", op))
		}
		for bit, name := range map[uint]string{1: "rre", 2: "rae", 3: "rwe", 4: "pkey_index", 5: "qkey", 6: "rnr_timeout", 12: "retry", 13: "rnr_retry", 14: "ack_timeout", 16: "port"} {
			if mask&(1<<bit) != 0 {
				mandatory = append(mandatory, name)
			}
		}
		if mask&(1<<7) != 0 {
			mandatory = append(mandatory, ibPrimaryPathFields...)
			mandatory = append(mandatory, "ack_timeout")
		}
		if mask&(1<<2) != 0 {
			mandatory = append(mandatory, "atomic_mode")
		}
		if mask&(1<<8) != 0 {
			mandatory = append(mandatory, "log_sra_max")
		}
		if mask&(1<<9) != 0 {
			mandatory = append(mandatory, "log_rra_max")
		}
		for _, name := range mandatory {
			ibSet(ctx[:], name, ibGet(c, name))
		}
		pkey, err := m.ib.port.PKey(uint16(ibGet(ctx[:], "pkey_index")))
		if err != nil {
			return err
		}
		next.PKey = pkey
		next.QKey = uint32(ibGet(ctx[:], "qkey"))
		mtu := ibGet(ctx[:], "mtu")
		if mtu != 0 {
			if mtu > 5 {
				return ibFailure("invalid InfiniBand QP MTU", nil)
			}
			next.MTU = 128 << mtu
		}
		if limit := 128 << m.ib.port.Snapshot().MTU; next.MTU > limit {
			if next.Type == transport.UD {
				// Linux programs a fixed maximum for UD QPs; each datagram
				// still has to fit the active port MTU.
				next.MTU = limit
			} else {
				return ibFailure("InfiniBand QP MTU exceeds the active port MTU", fmt.Errorf("QP %d requested %d maximum %d", next.QPN, next.MTU, limit))
			}
		}
		if err := m.configureInfiniBandPath(ctx[:], &next); err != nil {
			return err
		}
		next.DestinationQPN = uint32(ibGet(ctx[:], "remote_qpn"))
		next.SendPSN = uint32(ibGet(ctx[:], "send_psn"))
		next.ReceivePSN = uint32(ibGet(ctx[:], "recv_psn"))
		next.Retry = uint8(ibGet(ctx[:], "retry"))
		next.RNRRetry = uint8(ibGet(ctx[:], "rnr_retry"))
		next.RNRTimeout = uint8(ibGet(ctx[:], "rnr_timeout"))
		next.RemoteAtomic = ibGet(ctx[:], "rae") != 0
		next.RemoteRead = ibGet(ctx[:], "rre") != 0
		next.RemoteWrite = ibGet(ctx[:], "rwe") != 0
		// InfiniBand timeout encoding zero disables the ACK timer. Linux RXE
		// uses the same special case before applying the 4.096us exponent.
		next.Timeout = 0
		if timeout := ibGet(ctx[:], "ack_timeout"); timeout != 0 {
			next.Timeout = (4096 * time.Nanosecond) << timeout
		}
	}
	if next.Type == transport.UC && (next.RemoteRead || next.RemoteAtomic) {
		return ibFailure("InfiniBand UC does not support remote reads or atomics", nil)
	}
	if next.State == transport.Reset {
		if err := m.ib.sessions.canAdvance(); err != nil {
			return err
		}
	}
	if err := m.ib.engine.ModifyQP(next); err != nil {
		return err
	}
	q.config = next
	q.context = ctx
	state := uint64(next.State)
	if next.State == transport.Error {
		state = 6
	}
	ibSet(q.context[:], "state", state)
	if next.State == transport.Reset {
		m.advanceInfiniBandSession(q.config.QPN, true)
		q.sendConsumer = 0
		q.receiveConsumer = 0
		q.sendActive = false
	}
	return nil
}

func (m *Model) ringInfiniBand(uar, id uint32) bool {
	q := m.ib.qps[id]
	if q == nil {
		return false
	}
	if ibGet(q.context[:], "uar") == uint64(uar) && !q.noSQ {
		q.sendActive = true
		if m.notifier != nil {
			m.notifier.Notify()
		}
	}
	return true
}
