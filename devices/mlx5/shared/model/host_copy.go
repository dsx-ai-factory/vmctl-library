// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"errors"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/introspection"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/queue"
	"slices"
)

// Keep the shared channel's result attached to the queue that requested it.
// Completed results may otherwise be replaced by a different queue's retry.
func (m *Model) releaseIntrospectionCopy() {
	if m.introspectionCopy == nil {
		return
	}
	if backend, ok := m.introspection.(interface{ CancelIntrospection() }); ok {
		backend.CancelIntrospection()
	}
	m.introspectionCopy = nil
}

// Retry queues in stable, rotating order. Drop a lease whose queue was removed
// or stopped so abandoned work cannot block the remaining queues.
func (m *Model) rdmaPumpOrder() []uint32 {
	ids := make([]uint32, 0, len(m.rdmaQPs))
	live := false
	for id, q := range m.rdmaQPs {
		ids = append(ids, id)
		live = live || q == m.introspectionCopy && hostCopyRunnable(id, q)
	}
	if !live {
		m.releaseIntrospectionCopy()
	}
	slices.Sort(ids)
	start, _ := slices.BinarySearch(ids, m.hostCopyCursor)
	if start < len(ids) && ids[start] == m.hostCopyCursor {
		start++
	}
	return append(ids[start:], ids[:start]...)
}

func hostCopyRunnable(id uint32, q *rdmaQP) bool {
	return !q.retired && q.state == 3 && q.hostRingUMEM != 0 && q.dpaDUMEM == 0 && q.localPeer == id && q.context[172] == 3
}

func (m *Model) pumpHostCopy(id uint32, q *rdmaQP) error {
	if q.retired {
		return m.flushHostCopy(id, q)
	}
	if m.introspectionCopy != nil && m.introspectionCopy != q {
		return queue.ErrReceive
	}
	pending := false
	defer func() {
		if !pending {
			if m.introspectionCopy == q {
				m.releaseIntrospectionCopy()
			}
			m.hostCopyCursor = id
		}
	}()

	if q.retired || q.state != 3 || q.hostRingUMEM == 0 || q.dpaDUMEM != 0 || q.localPeer != id || q.context[172] != 3 {
		return dpa.ErrPermission
	}
	db, ok := m.userRing(q.dpaOwner, q.hostDoorbellUMEM, q.hostDoorbellOffset, 0, 3, 1)
	ring, ringOK := m.userRing(q.dpaOwner, q.hostRingUMEM, q.hostRingOffset, q.ring.LogSize, 6, 1)
	if !ok || !ringOK {
		return dpa.ErrPermission
	}
	var producer [4]byte
	if err := db.Transfer(m.memory, 4, producer[:], false); err != nil {
		return err
	}
	if q.localCopy == nil {
		q.localCopy = m.newHostCopyQueue(id, q, ring)
	}
	// Yield after collecting one host read so a continuously replenished queue
	// cannot keep reacquiring the shared channel ahead of waiting queues.
	rdma, copyKeys := q.localCopy.RDMA, q.localCopy.Copy
	completed := false
	run := func(hostRead bool, transfer func() error) error {
		if completed {
			return queue.ErrReceive
		}
		err := transfer()
		completed = hostRead && err == nil
		return err
	}
	q.localCopy.RDMA = func(read bool, lk uint32, la uint64, rk uint32, ra uint64, n uint32) error {
		return run(read && (rk == m.introspectionKey() || crossingKey(m.mkeys[rk>>8])), func() error {
			return rdma(read, lk, la, rk, ra, n)
		})
	}
	q.localCopy.Copy = func(sk uint32, sa uint64, dk uint32, da uint64, n uint32) error {
		return run(crossingKey(m.mkeys[sk>>8]), func() error {
			return copyKeys(sk, sa, dk, da, n)
		})
	}
	defer func() { q.localCopy.RDMA, q.localCopy.Copy = rdma, copyKeys }()
	err := q.localCopy.Submit(m.memory, uint16(binary.BigEndian.Uint32(producer[:])))
	if errors.Is(err, introspection.ErrPending) {
		m.introspectionCopy, pending = q, true
		return queue.ErrReceive
	}
	if errors.Is(err, queue.ErrSend) || errors.Is(err, dpa.ErrPermission) {
		available, checkErr := m.cqAvailable(q.dpaSendCQ)
		if checkErr != nil {
			return checkErr
		}
		if !available {
			return queue.ErrReceive
		}
		var control [64]byte
		if readErr := ring.Transfer(m.memory, uint64(q.localCopy.Consumer())*64, control[:], false); readErr != nil {
			return readErr
		}
		if m.ResourceTrace != nil {
			m.ResourceTrace("mlx5 local-rdma-reject qp=%d consumer=%d control=%x error=%v", id, q.localCopy.Consumer(), control, err)
		}
		var event [64]byte
		event[63] = 0xd0
		event[55] = 4
		binary.BigEndian.PutUint32(event[56:], uint32(control[3])<<24|id)
		binary.BigEndian.PutUint16(event[60:], uint16(q.localCopy.Consumer()))
		committed, completeErr := m.completeHostCopy(q.dpaSendCQ, event)
		if committed {
			q.retired = true
			q.consumer = q.localCopy.Consumer() + hostCopyBlocks(control[:], (binary.BigEndian.Uint32(producer[:])-q.localCopy.Consumer())&0xffff)
		}
		if completeErr != nil {
			return completeErr
		}
		q.retired = true
		return m.flushHostCopy(id, q)
	}
	return err
}

func hostCopyBlocks(control []byte, pending uint32) uint32 {
	blocks := uint32(1)
	if control[3] != 0x32 {
		blocks = max((uint32(control[7]&63)+3)/4, 1)
	}
	return min(blocks, pending)
}

func (m *Model) completeHostCopy(cqn uint32, event [64]byte) (bool, error) {
	cq := m.cqs[cqn]
	before := cq.producer
	err := m.completePacket(cqn, event)
	committed := cq.producer != before
	if err != nil && committed {
		// The CQE is already visible. EQ credit retries its notification;
		// the queue retry resumes later work without republishing this CQE.
		cq.pendingNotification = true
		m.tracePacketDrop(err)
		return true, queue.ErrReceive
	}
	return committed, err
}

// Once a queue errors, retire subsequent work with flush CQEs rather than
// executing it or leaving unsignaled WQEs outstanding. The existing consumer
// cursor and retired flag make CQ-credit retries and checkpoints resumable.
func (m *Model) flushHostCopy(id uint32, q *rdmaQP) error {
	db, ok := m.userRing(q.dpaOwner, q.hostDoorbellUMEM, q.hostDoorbellOffset, 0, 3, 1)
	ring, ringOK := m.userRing(q.dpaOwner, q.hostRingUMEM, q.hostRingOffset, q.ring.LogSize, 6, 1)
	if !ok || !ringOK {
		return dpa.ErrPermission
	}
	var producer [4]byte
	if err := db.Transfer(m.memory, 4, producer[:], false); err != nil {
		return err
	}
	pending := (binary.BigEndian.Uint32(producer[:]) - q.consumer) & 0xffff
	if pending > 1<<ring.LogSize {
		return nil
	}
	for pending > 0 {
		available, err := m.cqAvailable(q.dpaSendCQ)
		if err != nil {
			return err
		}
		if !available {
			return queue.ErrReceive
		}
		var control [64]byte
		if err := ring.Transfer(m.memory, uint64(q.consumer)*64, control[:], false); err != nil {
			return err
		}
		blocks := hostCopyBlocks(control[:], pending)
		var event [64]byte
		event[63], event[55] = 0xd0, 5
		binary.BigEndian.PutUint32(event[56:], uint32(control[3])<<24|id)
		binary.BigEndian.PutUint16(event[60:], uint16(q.consumer))
		committed, err := m.completeHostCopy(q.dpaSendCQ, event)
		if committed {
			q.consumer += blocks
			pending -= blocks
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (m *Model) copyOwnedKeys(owner uint16, pd, sk uint32, sa uint64, dk uint32, da uint64, n uint32) error {
	if owner == 0 || !m.userContexts[owner] || n == 0 || n > 1<<20 {
		return dpa.ErrPermission
	}
	// Alias flags cannot grant writes to the read-only host target.
	if crossingKey(m.mkeys[dk>>8]) {
		return dpa.ErrPermission
	}
	if crossingKey(m.mkeys[sk>>8]) {
		return m.readCrossingInto(owner, pd, sk, sa, dk, da, n)
	}
	if skey, dkey := m.registeredKeys[sk>>8], m.registeredKeys[dk>>8]; skey != nil && skey.klm != nil || dkey != nil && dkey.klm != nil {
		return m.copyIndirectKeys(owner, pd, sk, sa, dk, da, n)
	}
	sourceDevice := m.registeredKeys[sk>>8] != nil && m.registeredKeys[sk>>8].device
	destinationDevice := m.registeredKeys[dk>>8] != nil && m.registeredKeys[dk>>8].device
	if destinationDevice {
		if _, _, err := m.deviceKeyRange(owner, dk, pd, da, uint64(n), true); err != nil {
			return err
		}
	} else if !m.receiveKeyRange(owner, dk, pd, da, uint64(n)) {
		return dpa.ErrPermission
	}
	data := make([]byte, n)
	if sourceDevice {
		if err := m.transferDeviceKey(owner, sk, pd, sa, data, false); err != nil {
			return err
		}
	} else {
		if !m.keyAllows(sk, pd, false) {
			return dpa.ErrPermission
		}
		if err := m.readOwnedRegisteredMemory(owner, sk, sa, data); err != nil {
			return err
		}
	}
	if destinationDevice {
		return m.transferDeviceKey(owner, dk, pd, da, data, true)
	}
	ok, err := m.receiveKeyWrite(owner, dk, pd, da, data)
	if err != nil {
		return err
	}
	if !ok {
		return dpa.ErrPermission
	}
	return nil
}

func (m *Model) newHostCopyQueue(id uint32, q *rdmaQP, ring dmaRing) *queue.CopyQueue {
	pd := uint32(qpGet(q.context[:], 0x28, 24))
	return &queue.CopyQueue{Update: func(w []byte) error {
		ctx := make([]byte, 240)
		set(ctx[48:], "wq", "pd", uint64(pd))
		ok, err := m.applyIndirectUMR(&nicObject{owner: q.dpaOwner, registrationOnly: true, context: ctx}, w)
		if err != nil {
			return err
		}
		if !ok {
			return dpa.ErrPermission
		}
		return nil
	}, RDMA: func(read bool, lk uint32, la uint64, rk uint32, ra uint64, n uint32) error {
		if rk == m.introspectionKey() {
			// The physical target is advertised for crossing-key registration,
			// not as an unbounded user-QP remote key.
			return dpa.ErrPermission
		}
		permission := "rw"
		if read {
			permission = "rr"
		}
		if get(m.mkeys[rk>>8], "mkc", permission) == 0 {
			return dpa.ErrPermission
		}
		if read {
			return m.copyOwnedKeys(q.dpaOwner, pd, rk, ra, lk, la, n)
		}
		return m.copyOwnedKeys(q.dpaOwner, pd, lk, la, rk, ra, n)
	}, QPN: id, PD: uint32(qpGet(q.context[:], 0x28, 24)), Ring: ring,
		Copy: func(sk uint32, sa uint64, dk uint32, da uint64, n uint32) error {
			return m.copyOwnedKeys(q.dpaOwner, uint32(qpGet(q.context[:], 0x28, 24)), sk, sa, dk, da, n)
		},
		Complete: func(counter uint16, opcode byte) error {
			return m.completeLocalQP(q.dpaSendCQ, id, counter, 0, opcode, false)
		},
	}
}
