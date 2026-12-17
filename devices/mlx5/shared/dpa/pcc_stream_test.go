// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import (
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dma"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/queue"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/rc"
)

// A test host endpoint with posted receive slots. Completion is generated only
// by the production SEND consumer after actual payload transfer to host memory.
type pccStreamHost struct {
	events                *PCCEvents
	process               Handle
	pacer                 *rc.Pacer
	workerArmed           bool
	workerConsumed        uint32
	congestion            *CongestionUpdate
	channel               *pccChannel
	send                  queue.SendQueue
	receive               queue.ReceiveQueue
	host                  *Space
	received, completions uint32
}

func (s *pccStreamHost) Busy() (bool, error) { return false, nil }
func (s *pccStreamHost) SubmitSend(memory dma.Memory, qpn uint32, producer uint16) error {
	if qpn == 22 && s.channel != nil {
		return s.channel.send.Submit(memory, qpn, producer)
	}
	s.send.Complete = func(counter uint16, opcode byte) error {
		// One completion per posted receive, bounded by the initial CQ capacity.
		if s.completions >= 16 {
			return ErrLimit
		}
		var event [64]byte
		binary.BigEndian.PutUint32(event[56:], uint32(opcode)<<24|qpn)
		binary.BigEndian.PutUint16(event[60:], counter)
		ring := dma.Ring{Pages: []uint64{0x94001000}, PageShift: 12, LogSize: 4, LogStride: 6}
		if err := queue.Publish(memory, ring, s.completions, event[:]); err != nil {
			return err
		}
		s.completions++
		return nil
	}
	err := s.send.Submit(memory, qpn, producer)
	s.send.Complete = nil // Do not retain process memory beyond this call.
	return err
}
func newPCCStreamHost() (*pccStreamHost, error) {
	host, err := NewSpace(16384, 1)
	if err != nil {
		return nil, err
	}
	if err := host.Map(0, 16384, Readable|Writable, nil); err != nil {
		return nil, err
	}
	s := &pccStreamHost{host: host}
	s.send = queue.SendQueue{QPN: 0, PD: 1, Ring: dma.Ring{Pages: []uint64{0x94002000}, PageShift: 12, LogSize: 4, LogStride: 6}}
	s.send.ReadKey = func(memory dma.Memory, key, pd uint32, address uint64, dst []byte) error {
		// One registered device MR, matching this fixture's stream data slots.
		if key != 1 || pd != 1 || address < 0x96000000 || address > 0x96002000 || uint64(len(dst)) > 0x96002000-address {
			return ErrPermission
		}
		return memory.Read(address, dst)
	}

	// Actual posted host RQ descriptors: each names a registered512-byte buffer.
	descriptors := make([]byte, 256)
	for i := 0; i < 16; i++ {
		binary.BigEndian.PutUint32(descriptors[i*16:], 512)
		binary.BigEndian.PutUint32(descriptors[i*16+4:], 2)
		binary.BigEndian.PutUint64(descriptors[i*16+8:], uint64(i)*512)
	}
	if err := host.Write(8192, descriptors); err != nil {
		return nil, err
	}
	s.receive = queue.ReceiveQueue{PD: 1, Ring: dma.Ring{Pages: []uint64{8192}, PageShift: 12, LogSize: 4, LogStride: 4}}
	s.receive.CheckKey = func(key, pd uint32, address, length uint64) error {
		if key != 2 || pd != 1 || address > 8192 || length > 8192-address {
			return ErrPermission
		}
		return nil
	}
	s.receive.WriteKey = func(key, pd uint32, address uint64, payload []byte) error { return host.Write(address, payload) }
	s.receive.Complete = func(counter uint16, length uint32) error {
		var event [64]byte
		binary.BigEndian.PutUint32(event[44:], length)
		binary.BigEndian.PutUint32(event[56:], 7)
		binary.BigEndian.PutUint16(event[60:], counter)
		event[63] = 0x20
		if err := queue.Publish(host, dma.Ring{Pages: []uint64{12288}, PageShift: 12, LogSize: 4, LogStride: 6}, s.received, event[:]); err != nil {
			return err
		}
		s.received++
		return nil
	}
	s.send.Deliver = func(payload []byte) error { return s.receive.Deliver(host, 16, payload) }

	return s, nil
}

func (s *pccStreamHost) ArmCQ(id, consumer uint32) error {
	if id == 9 && s.channel != nil && consumer == s.channel.cq {
		s.channel.armed = consumer
		return nil
	}
	if id != 7 || consumer != s.workerConsumed {
		return ErrRange
	}
	s.workerArmed = true
	return nil
}

// One fixture-owned outstanding event. This records the vendor's rate output;
// production packet pacing and PCC_CONFIG ownership are separate model work.
func (s *pccStreamHost) ApplyCongestionUpdate(update CongestionUpdate) error {
	return s.events.Apply(1, s.process, update, func(flow uint64, u CongestionUpdate) error {
		if flow != 0x123 || s.pacer == nil || u.Probe || u.ProbeSlot != 0 {
			return ErrPermission
		}
		if err := s.pacer.SetReciprocal(u.ReciprocalRate); err != nil {
			return err
		}
		s.congestion = &u
		s.workerConsumed++
		return nil
	})
}
