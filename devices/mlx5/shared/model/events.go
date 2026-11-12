// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"errors"
	"slices"
	"time"

	"github.com/nvidia-dev/vmctl/devices/mlx5/shared/roce"

	"github.com/nvidia-dev/vmctl/devices/mlx5/shared/limits"
	"github.com/nvidia-dev/vmctl/devices/mlx5/shared/statistics"
	"github.com/nvidia-dev/vmctl/pkg/device"
)

type waitReason byte

const (
	waitNone waitReason = iota
	waitCompletion
	waitTransport
	waitLink
)

type workKind byte

const (
	workSend workKind = iota
	workReceive
	workSwitch
	workHostReceive
	workHairpin
	workDPA
	workDPASend
	workDPACQArm
)

type packetWork struct {
	cq    *completionQueue
	model *Model
	sq    *nicObject
	id    uint32
	kind  workKind
}

func (m *Model) dispatchOwner() *Model {
	if m.sf != nil {
		return m.parent
	}
	return m
}

func (m *Model) SetNotifier(notifier device.Notifier) { m.notifier = notifier }

func (m *Model) schedule(work packetWork) {
	owner := m.dispatchOwner()
	if owner.queued == nil {
		owner.queued = make(map[packetWork]bool)
	}
	if !owner.queued[work] {
		owner.queued[work] = true
		if len(owner.ready) == cap(owner.ready) {
			// Retain consumed slots instead of allocating as the FIFO advances.
			// Compact only with room for at least as many new items as live
			// ones, so copying remains amortized rather than per dequeue.
			if len(owner.ready)+1 <= cap(owner.readyBuffer)/2 {
				ready := owner.readyBuffer[:len(owner.ready)]
				copy(ready, owner.ready)
				clear(owner.ready) // The exhausted tail cannot overlap the new prefix.
				owner.ready = ready
			} else {
				owner.ready = slices.Grow(owner.ready, len(owner.ready)+2)
				owner.readyBuffer = owner.ready[:0]
			}
		}
		owner.ready = append(owner.ready, work)
	}
	if owner.notifier != nil && !owner.dispatching {
		owner.notifier.Notify()
	}
}

func (m *Model) ringSQ(uar, id uint32) {
	if q := m.rdmaQPs[id]; q != nil && q.dpaOwner != 0 {
		if q.retired || q.state != 3 || q.hostRingUMEM == 0 || (q.localRQ == nil && q.localPeer != id) || q.dpaUAR != uar || !m.userContexts[q.dpaOwner] || !m.resources[resourceKey{0x802, uar}] || m.resourceOwners[resourceKey{0x802, uar}] != q.dpaOwner {
			return
		}
		if notifier := m.dispatchOwner().notifier; notifier != nil {
			notifier.Notify()
		}
		return
	}

	if q := m.rdmaQPs[id]; q != nil && q.dpaOwner == 0 && qpGet(q.context[:], 0x68, 24) == uint64(uar) {
		if m.notifier != nil {
			m.notifier.Notify()
		}
		return
	}
	sq := m.objects[resourceKey{0x904, id}]
	if sq == nil {
		sq = m.objects[resourceKey{0x500, id}]
	}
	if sq == nil || !sq.sendRunnable() || get(sq.context[48:], "wq", "uar_page") != uint64(uar) {
		return
	}
	m.schedule(packetWork{model: m, sq: sq, id: id})
}

func (m *Model) cancelSQ(id uint32, sq *nicObject) {
	owner := m.dispatchOwner()
	work := packetWork{model: m, sq: sq, id: id}
	delete(owner.blocked, work)
	delete(owner.queued, work)
	owner.ready = slices.DeleteFunc(owner.ready, func(w packetWork) bool { return w == work })
}

func (m *Model) cancelPacketWork() {
	owner := m.dispatchOwner()
	owner.ready = slices.DeleteFunc(owner.ready, func(w packetWork) bool { return w.model == m })
	for work := range owner.queued {
		if work.model == m {
			delete(owner.queued, work)
		}
	}
	for work := range owner.blocked {
		if work.model == m {
			delete(owner.blocked, work)
		}
	}
}

func (m *Model) resumeCompletion(id uint32) {
	owner := m.dispatchOwner()
	for work, reason := range owner.blocked {
		if work.model == m && reason == waitCompletion && (work.kind == workDPASend || work.sq != nil && get(work.sq.context, "sqc", "cqn") == uint64(id)) {
			delete(owner.blocked, work)
			m.schedule(work)
		}
	}
}

func (m *Model) HandleEvents() error {
	if err := m.pollPendingCommand(time.Now()); err != nil {
		return err
	}
	m.syncPhysicalPort()
	owner := m.dispatchOwner()
	if owner.completionRetry != nil {
		owner.completionRetry.Stop()
		owner.completionRetry = nil
	}
	owner.dispatching = true
	defer func() {
		owner.dispatching = false
		if owner.notifier != nil {
			if owner.pendingCommand != nil || len(owner.remoteVportPending) > 0 || len(owner.dpaProcessEvents) > 0 || len(owner.functionChangePending) > 0 || len(owner.portChangePending) > 0 || owner.sfEventsPending() {
				owner.completionRetry = time.AfterFunc(10*time.Millisecond, owner.notifier.Notify)
			}
			for _, reason := range owner.blocked {
				if reason == waitCompletion && owner.completionRetry == nil {
					// The timer only requests dispatch. All DMA and model state
					// access remain on the owning frontend's event thread.
					owner.completionRetry = time.AfterFunc(10*time.Millisecond, owner.notifier.Notify)
					break
				}
			}
		}
		if len(owner.ready) != 0 && owner.notifier != nil {
			owner.notifier.Notify()
		}
	}()
	for i := range m.sfs {
		if child := m.sfs[i].model; child != nil {
			if err := child.flushPortChanges(); err != nil {
				return err
			}
		}
		if err := m.notifySFState(uint16(SFBaseID + i)); err != nil {
			return err
		}
	}
	if err := m.flushDPAProcessEvents(); err != nil {
		return err
	}
	if err := m.flushManagementEvent(m.functionChangePending, 0x0e); err != nil {
		return err
	}
	if err := m.flushVFVportEvents(); err != nil {
		return err
	}
	if err := m.flushManagementEvent(m.remoteVportPending, 0x0d); err != nil {
		return err
	}
	if err := m.flushPortChanges(); err != nil {
		return err
	}
	for work, reason := range owner.blocked {
		if reason == waitCompletion || reason == waitTransport || reason == waitLink && work.model.linkUp() {
			delete(owner.blocked, work)
			owner.schedule(work)
		}
	}

	if m.preboot.Active {
		m.cancelPacketWork()
		return m.handlePreboot()
	}
	owner.schedule(packetWork{model: m, kind: workReceive})
	var result error

	for budget := 0; budget < 64 && len(owner.ready) != 0; budget++ {
		work := owner.ready[0]
		owner.ready[0] = packetWork{}
		if len(owner.ready) == 1 {
			owner.ready = owner.ready[:0]
		} else {
			owner.ready = owner.ready[1:]
		}
		delete(owner.queued, work)
		delete(owner.blocked, work)
		if !work.model.initialized {
			continue
		}
		more, err := work.run()
		if err != nil {
			result = errors.Join(result, err)
		}
		if more {
			owner.schedule(work)
		}
	}
	return errors.Join(result, m.pumpRDMA())
}

func (w packetWork) run() (bool, error) {
	m := w.model
	switch w.kind {
	case workDPACQArm:
		return false, m.runDPACQArm(w.id, w.cq)
	case workDPASend:
		return m.runDPASend(w.id)
	case workDPA:
		return m.runDPAThread(w.id)
	case workHairpin:
		return m.processHairpin(w.id, w.sq), nil
	case workSend:
		kind := uint16(0x904)
		if w.sq.registrationOnly {
			kind = 0x500
		}
		if m.objects[resourceKey{kind, w.id}] != w.sq || !w.sq.sendRunnable() {
			return false, nil
		}
		progress, err := m.transmit(w.id, w.sq)
		if err != nil {
			set(w.sq.context, "sqc", "state", 3)
			return false, err
		}
		if !progress && w.sq.wait != waitNone {
			owner := m.dispatchOwner()
			if owner.blocked == nil {
				owner.blocked = make(map[packetWork]waitReason)
			}
			owner.blocked[w] = w.sq.wait
		}
		return progress, nil
	default:
		if m.link == nil {
			return false, nil
		}
		frame, ok := m.link.TryReceive()
		if !ok {
			return false, nil
		}
		receivedFrame := frame
		defer func() { device.ReleasePacketConsume(receivedFrame) }()
		if !m.linkUp() {
			// Keep draining non-gated packet links while down, without DMA.
			m.stats.Add(statistics.RXLinkDownDrops, 1)
			return true, nil
		}
		if len(frame) < 14 || len(frame) > limits.MaxFrame {
			m.stats.Add(statistics.RXInvalidFrame, 1)
			return true, nil
		}
		if roce.IsPacket(frame) {
			return true, m.receiveRDMA(frame)
		}

		rqn, flowTag, registerB, frame, match, err := m.steerPacket(packetMatch(frame), frame, 0)
		if err != nil {
			m.tracePacketDrop(err)
			m.stats.Add(statistics.RXNoQueue, 1)
			return true, nil
		}
		rq := m.objects[resourceKey{0x908, rqn}]
		if rq == nil || get(rq.context, "rqc", "state") != 1 {
			m.stats.Add(statistics.RXNoQueue, 1)
			return true, nil
		}
		// Ingress from the external link cannot be un-received: a starved RQ
		// drops here immediately, matching real hardware's rx_out_of_buffer.
		if _, err := m.dispatchReceive(rq, frame, flowTag, registerB, match, 0); err != nil {
			set(rq.context, "rqc", "state", 3)
			return true, err
		}
		return true, nil
	}
}

// Child SF notifications share the root callback owner and retry timer.
func (m *Model) sfEventsPending() bool {
	if len(m.sfEvents) > 0 {
		return true
	}
	for i := range m.sfs {
		if child := m.sfs[i].model; child != nil && len(child.portChangePending) > 0 {
			return true
		}
	}
	return false
}
