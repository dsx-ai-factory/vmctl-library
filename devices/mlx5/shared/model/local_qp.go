// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dma"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/queue"
)

func (m *Model) localQPTransition(qp *rdmaQP, in, out []byte) error {
	fail := func(s byte) error { m.resourceFailure(out, s); return nil }
	r, status := dpa.DecodeQPTransition(in, len(out))
	if status != 0 {
		return fail(status)
	}
	if qp.state != r.From {
		return fail(4)
	}
	if r.To == 2 {
		peer := m.rdmaQPs[r.Peer]
		selfCopy := peer == qp && qp.hostRingUMEM != 0 && qp.dpaDUMEM == 0 && qp.context[172] == 3 && qp.context[10]&0x80 == 0
		if !selfCopy && (peer == nil || peer == qp || peer.dpaOwner != qp.dpaOwner || peer.context[1] != qp.context[1] || (peer.dpaDUMEM == 0) == (qp.dpaDUMEM == 0)) {
			return fail(5)
		}
		qp.localPeer = r.Peer
	}
	// Merge only transition fields; PD, UAR, CQs and queue geometry remain owned
	// by the original creation context.
	spans := [][2]int{{168, 172}}
	switch r.To {
	case 1:
		spans = append(spans, [2]int{2, 3}, [2]int{61, 62}, [2]int{146, 147})
	case 2:
		spans = append(spans, [2]int{8, 9}, [2]int{20, 28}, [2]int{145, 146}, [2]int{148, 152}, [2]int{61, 62})
	case 3:
		spans = append(spans, [2]int{32, 33}, [2]int{113, 115}, [2]int{120, 124})
	}
	for _, span := range spans {
		copy(qp.context[span[0]:span[1]], r.Context[span[0]:span[1]])
	}
	qp.state = r.To
	return nil
}

// submitLocalSend runs serialized queue work outside the interpreter lock.
// The outbox adapter must enqueue this work rather than invoke it inside Run.
func (m *Model) submitLocalSend(owner uint16, id uint32, producer uint16) error {
	qp := m.rdmaQPs[id]
	if qp == nil || owner == 0 || qp.dpaOwner != owner || !m.userContexts[owner] || qp.dpaDUMEM == 0 || qp.state != 3 {
		return queue.ErrSend
	}
	peerID := qp.localPeer
	peer := m.rdmaQPs[peerID]
	if peer == nil || peer.dpaOwner != owner || peer.hostRingUMEM == 0 || peer.state < 2 || peer.state > 3 || peer.localPeer != id {
		return queue.ErrReceive
	}
	if qp.localSend == nil {
		qp.localSend = m.newDeviceSendQueue(owner, id, qp, peerID)
	}
	return qp.localSend.Submit(dpaQueueMemory{m.dpaProcesses, owner, qp.dpaDUMEM}, id, producer)
}

func (m *Model) deliverLocalReceive(owner uint16, id, sender uint32, payload []byte) error {
	qp := m.rdmaQPs[id]
	if qp != nil && qp.dpaDUMEM != 0 {
		return m.deliverDeviceReceive(owner, id, sender, payload)
	}
	if qp != nil && qp.hostEndpoint && !qp.retired && qp.dpaOwner == owner && m.userContexts[owner] && qp.state == 3 && qp.localPeer == sender && qp.control != nil {
		peer := m.rdmaQPs[sender]
		if peer == nil || peer.retired || peer.dpaOwner != owner || peer.localPeer != id || peer.state != 3 {
			return queue.ErrReceive
		}
		return qp.control.Deliver(payload)
	}
	if qp == nil || qp.hostEndpoint || qp.dpaOwner != owner || qp.hostRingUMEM == 0 || qp.state < 2 || qp.state > 3 || qp.localPeer != sender {
		return queue.ErrReceive
	}
	logRQ := qp.ring.LogSize
	if qp.localRQ != nil {
		logRQ = qp.localRQ.LogSize
	}
	ring, ok := m.userRing(owner, qp.hostRingUMEM, qp.hostRingOffset, logRQ, 4, 1)
	db, dbOK := m.userRing(owner, qp.hostDoorbellUMEM, qp.hostDoorbellOffset, 0, 3, 1)
	if !ok || !dbOK {
		return queue.ErrReceive
	}
	var producer [4]byte
	if err := db.Transfer(m.memory, 0, producer[:], false); err != nil {
		return err
	}
	if qp.localReceive == nil {
		qp.localReceive = m.newHostReceiveQueue(owner, id, qp)
	}
	qp.localReceive.Ring = ring
	return qp.localReceive.Deliver(m.memory, uint16(binary.BigEndian.Uint32(producer[:])), payload)
}

func (m *Model) completeLocalQP(cqn, qpn uint32, counter uint16, length uint32, opcode byte, receive bool) error {
	available, err := m.cqAvailable(cqn)
	if err != nil {
		return err
	}
	if !available {
		return queue.ErrReceive
	}
	cq := m.cqs[cqn]
	var event [64]byte
	binary.BigEndian.PutUint32(event[44:], length)
	binary.BigEndian.PutUint32(event[56:], uint32(opcode)<<24|qpn)
	binary.BigEndian.PutUint16(event[60:], counter)
	if receive {
		event[63] = 0x20
	}
	before := cq.producer
	err = m.completePacket(cqn, event)
	if err != nil && cq.producer != before {
		// Data and CQ ownership are committed; retry only the delayed EQ event.
		cq.pendingNotification = true
		m.tracePacketDrop(err)
		return nil
	}
	return err
}

// deliverDeviceReceive consumes a posted DPA RQ outside the interpreter lock.
// Duplex creation supplies localRQ; zero-RQ logger queues remain unsupported.
func (m *Model) deliverDeviceReceive(owner uint16, id, sender uint32, payload []byte) error {
	q := m.rdmaQPs[id]
	peer := m.rdmaQPs[sender]
	if owner == 0 || !m.userContexts[owner] || q == nil || q.retired || q.dpaOwner != owner || q.dpaDUMEM == 0 || q.localRQ == nil || q.state < 2 || q.state > 3 || q.localPeer != sender || peer == nil || peer.retired || peer.dpaOwner != owner || peer.hostRingUMEM == 0 || peer.state != 3 || peer.localPeer != id {
		return queue.ErrReceive
	}
	cq := m.cqs[q.dpaReceiveCQ]
	if cq == nil || cq.owner != owner || cq.dumem != q.dpaDUMEM {
		return queue.ErrReceive
	}
	memory := dpaQueueMemory{m.dpaProcesses, owner, q.dpaDUMEM}
	var producer [4]byte
	if err := memory.Read(q.dpaDoorbell, producer[:]); err != nil {
		return err
	}
	if q.localReceive == nil {
		q.localReceive = m.newDeviceReceiveQueue(owner, id, q)
	}
	return q.localReceive.Deliver(memory, uint16(binary.BigEndian.Uint32(producer[:])), payload)
}

func (m *Model) newDeviceSendQueue(owner uint16, id uint32, qp *rdmaQP, peerID uint32) *queue.SendQueue {
	return &queue.SendQueue{QPN: id, PD: uint32(qpGet(qp.context[:], 0x28, 24)), Ring: qp.ring,
		ReadKey: func(_ dma.Memory, key, pd uint32, address uint64, dst []byte) error {
			return m.transferDeviceKey(owner, key, pd, address, dst, false)
		},
		Deliver: func(payload []byte) error { return m.deliverLocalReceive(owner, peerID, id, payload) },
		Complete: func(counter uint16, opcode byte) error {
			return m.completeLocalQP(qp.dpaSendCQ, id, counter, 0, opcode, false)
		},
	}
}

func (m *Model) newHostReceiveQueue(owner uint16, id uint32, qp *rdmaQP) *queue.ReceiveQueue {
	return &queue.ReceiveQueue{PD: uint32(qpGet(qp.context[:], 0x28, 24)),
		CheckKey: func(key, pd uint32, address, length uint64) error {
			if !m.receiveKeyRange(owner, key, pd, address, length) {
				return dpa.ErrPermission
			}
			return nil
		},
		WriteKey: func(key, pd uint32, address uint64, data []byte) error {
			ok, err := m.receiveKeyWrite(owner, key, pd, address, data)
			if err != nil {
				return err
			}
			if !ok {
				return dpa.ErrPermission
			}
			return nil
		},
		Complete: func(counter uint16, length uint32) error {
			return m.completeLocalQP(qp.dpaReceiveCQ, id, counter, length, 0, true)
		},
	}
}

func (m *Model) newDeviceReceiveQueue(owner uint16, id uint32, q *rdmaQP) *queue.ReceiveQueue {
	return &queue.ReceiveQueue{PD: uint32(qpGet(q.context[:], 0x28, 24)), Ring: *q.localRQ,
		CheckKey: func(key, pd uint32, address, length uint64) error {
			mid, _, err := m.deviceKeyRange(owner, key, pd, address, length, true)
			if err != nil {
				return err
			}
			if mid != q.dpaDUMEM {
				return dpa.ErrPermission
			}
			return nil
		},
		WriteKey: func(key, pd uint32, address uint64, data []byte) error {
			return m.transferDeviceKey(owner, key, pd, address, data, true)
		},
		Complete: func(counter uint16, length uint32) error {
			return m.completeLocalQP(q.dpaReceiveCQ, id, counter, length, 0, true)
		},
	}
}
