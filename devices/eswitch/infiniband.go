// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package eswitch

import (
	"encoding/binary"
	"fmt"
	"log"
	"time"

	"github.com/nvidia-dev/vmctl/devices/mlx5/ib/management"
	"github.com/nvidia-dev/vmctl/devices/mlx5/ib/transport"
	"github.com/nvidia-dev/vmctl/internal/diagnostic"
	"github.com/nvidia-dev/vmctl/pkg/device"
)

// InfiniBandLink carries virtual IB packets, never Ethernet frames. Poll and
// all other methods run only on the frontend. The adapter authenticates peers
// and rejects packets from earlier attachment/reset generations.
type InfiniBandLink interface {
	Poll() error
	Connected() bool
	Transmit([]byte) device.SendResult
	Receive() ([]byte, bool)
	Reset()
}

type infiniBandState struct {
	port         *management.Port
	engine       *transport.Engine
	link         InfiniBandLink
	qps          map[uint32]*infiniBandQP
	pending      []byte
	managementTX [][]byte
	localSMP     []transport.Packet
	completion   *transport.Completion
	connected    bool
	nextQP       uint32
	nextMKey     uint32
	faultedCQs   map[uint32]bool
	sessions     infiniBandSessions
	faults       *infiniBandFaults
}

// Retained verbs clients need separate PDs and CQs even after their traffic
// finishes. Keep the IB profile bounded at 128 objects of each advertised kind.
const infiniBandLogMaxResources = 7
const infiniBandMaxResources = 1 << infiniBandLogMaxResources

// NewInfiniBand selects a distinct, single-port IB firmware profile. Identity
// is provided by the device-owned persistent store before the guest starts.
func NewInfiniBand(memory device.Memory, identity management.Config) (*Engine, error) {
	port, err := management.New(identity)
	if err != nil {
		return nil, err
	}
	m, err := New(memory)
	if err != nil {
		return nil, err
	}
	engine, err := transport.New(transport.Config{MaxQPs: infiniBandMaxQPs, QueueDepth: 1024,
		MaxSGEs: 31, MaxMessage: 1 << 20, PacketQueue: 256, MaxQueuedBytes: 8 << 20,
		// A disconnect may flush every posted SQ/RQ entry at once.
		CompletionQueue: infiniBandMaxQPs * (2*1024 + 1)}, infiniBandMemory{m})
	if err != nil {
		return nil, err
	}
	m.ib = &infiniBandState{port: port, engine: engine}
	m.syncInfiniBandGIDs()
	m.resetResources()
	return m, nil
}

func (m *Engine) SetInfiniBandLink(link InfiniBandLink) { m.ib.link = link }

// ConfigureInfiniBandIdentity is called once from OnAttach, before firmware
// enablement. Metadata generation has no device filesystem and uses a placeholder.
func (m *Engine) ConfigureInfiniBandIdentity(identity management.Config) error {
	if m.ib == nil || m.enabled {
		return ibFailure("InfiniBand identity cannot change after HCA enablement", nil)
	}
	port, err := management.New(identity)
	if err != nil {
		return err
	}
	m.ib.port = port
	m.syncInfiniBandGIDs()
	return nil
}

func infiniBandCaps() [256]byte {
	caps := generalCaps()
	// Stock mlx5_ib requires the two reserved XRCD/receive resources even
	// for RC/UD. Retain their existing capability; XRC data QPs are rejected.
	for _, name := range []string{"eth_net_offloads", "nic_flow_table", "hca_cap_2", "ib_virt"} {
		set(caps[:], "cmd_hca_cap", name, 0)
	}
	for name, value := range map[string]uint64{
		"port_type": 0, "num_ports": 1, "rc": 1, "uc": 1, "ud": 1, "vhca_id": 1,
		// PMA uses MAD_IFC: the driver's local counter helper does not
		// initialize a complete wire reply header for received PMA requests.
		"vport_counters": 0,
		"log_max_msg":    20, "log_max_qp": infiniBandLogMaxResources, "log_max_qp_sz": 12,
		"log_max_pd": infiniBandLogMaxResources, "log_max_cq": infiniBandLogMaxResources,
		"log_max_uctx":             infiniBandLogMaxResources,
		"log_max_transport_domain": infiniBandLogMaxResources,
		"log_max_mkey":             infiniBandLogMaxMKeys,
		// Legacy mlx5 QPs reserve 192 bytes of operation overhead before
		// inline data, even when the requested operation is ordinary SEND.
		"max_wqe_sz_sq": 512, "max_wqe_sz_rq": 128,
		"atomic": 1, "log_max_ra_req_qp": 4, "log_max_ra_res_qp": 4,
	} {
		set(caps[:], "cmd_hca_cap", name, value)
	}
	return caps
}

func (m *Engine) resetInfiniBand() {
	m.ib.faults.reset("reset")
	m.ib.engine.Reset()
	m.ib.port.Reset()
	m.ib.engine.SetLID(0)
	m.syncInfiniBandGIDs()
	m.ib.port.SetLink(false)
	m.ib.qps = make(map[uint32]*infiniBandQP)
	m.ib.pending, m.ib.managementTX, m.ib.completion = nil, nil, nil
	m.ib.localSMP = nil
	m.ib.connected = false
	m.ib.nextQP, m.ib.nextMKey = 2, 1
	m.ib.faultedCQs = make(map[uint32]bool)
	m.ib.sessions = newInfiniBandSessions()
	if m.ib.link != nil {
		m.ib.link.Reset()
	}
}

func ibFailure(summary string, cause error) error {
	return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: summary, Cause: cause}
}

func (m *Engine) rejectInfiniBand(out []byte, status byte, err error) {
	log.Printf("warning: %v", err)
	m.resourceFailure(out, status)
}

func (m *Engine) infiniBandCommand(op uint16, in, out []byte) (bool, error) {
	if handled, err := m.handleInfiniBandVPort(op, in, out); handled {
		return true, err
	}
	if op == 0x200 && len(in) >= 4 && binary.BigEndian.Uint16(in[2:4]) != 0 {
		m.rejectInfiniBand(out, 3, ibFailure("InfiniBand requires kernel-managed memory registration", nil))
		return true, nil
	}
	if op >= 0x500 && op <= 0x50b || op == 0x50e {
		// The existing kernel UMR queue remains the registration engine.
		if op == 0x500 && len(in) >= 256 && in[25] == 12 {
			return false, nil
		}
		if op != 0x500 && len(in) >= 12 {
			if obj := m.objects[resourceKey{0x500, binary.BigEndian.Uint32(in[8:12]) & 0xffffff}]; obj != nil && obj.registrationOnly {
				return false, nil
			}
		}
		return true, m.infiniBandQPCommand(op, in, out)
	}
	if m.infiniBandAtomicCapsCommand(op, in, out) {
		return true, nil
	}
	if op == 0x100 && binary.BigEndian.Uint16(in[6:8])>>1 != 0 {
		m.resourceFailure(out, 2)
		return true, nil
	}
	if op == 0x50d {
		if len(in) != 272 || len(out) < 272 || in[11] != 1 || in[10] != 0 || !allZero(in[2:6]) || binary.BigEndian.Uint16(in[6:8]) & ^uint16(3) != 0 || !allZero(in[12:16]) {
			m.rejectInfiniBand(out, 3, ibFailure("invalid InfiniBand MAD_IFC request", nil))
			return true, nil
		}
		if !m.initialized {
			m.resourceFailure(out, 4)
			return true, nil
		}
		before := m.ib.port.Snapshot()
		var response []byte
		var err error
		if in[17] == ibClassPerformance {
			response, err = m.handleInfiniBandPMA(in[16:])
		} else {
			response, err = m.ib.port.HandleMAD(in[16:])
		}
		if err != nil {
			log.Printf("warning: %v", err)
		}
		if response == nil {
			m.resourceFailure(out, 3)
			return true, nil
		}
		copy(out[16:], response)
		return true, m.infiniBandPortChanged(before)
	}
	// PCAP is used by the legacy IB path when OpenSM registers as an SM.
	if op == 0x805 && len(in) >= 16 && binary.BigEndian.Uint16(in[10:12]) == 0x5001 {
		if !m.initialized {
			m.resourceFailure(out, 4)
			return true, nil
		}
		if len(in) != 36 || len(out) < 36 || in[17] != 1 || binary.BigEndian.Uint16(in[6:8]) > 1 {
			m.resourceFailure(out, 3)
			return true, nil
		}
		if binary.BigEndian.Uint16(in[6:8]) == 0 {
			m.ib.port.SetSMEnabled(binary.BigEndian.Uint32(in[20:24])&2 != 0)
		}
		copy(out[16:], in[16:])
		info := m.ib.port.PortInfo()
		copy(out[20:24], info[20:24])
		return true, nil
	}
	return false, nil
}

func (m *Engine) infiniBandPortChanged(before management.Snapshot) error {
	after := m.ib.port.Snapshot()
	m.ib.engine.SetLID(after.LID)
	m.syncInfiniBandGIDs()
	var data [32]byte
	data[8] = 1 << 4
	if after.MTU < before.MTU {
		limit := 128 << after.MTU
		for _, q := range m.ib.qps {
			if q.config.QPN > 1 && q.config.MTU > limit && q.config.State != transport.Reset && q.config.State != transport.Error {
				if err := m.failInfiniBandQP(q, ibFailure("InfiniBand port MTU no longer permits the QP path", fmt.Errorf("QP %d path MTU %d port MTU %d", q.config.QPN, q.config.MTU, limit))); err != nil {
					return err
				}
			}
		}
	}
	if before.PKeys != after.PKeys {
		// Changing an active partition must not leave a QP able to access its
		// former partition. The driver/application recreates the affected QP.
		for _, q := range m.ib.qps {
			index := ibGet(q.context[:], "pkey_index")
			if q.config.QPN != 0 && index < management.PKeyCapacity && before.PKeys[index] != after.PKeys[index] && q.config.State != transport.Reset && q.config.State != transport.Error {
				if err := m.failInfiniBandQP(q, ibFailure("InfiniBand QP partition changed", fmt.Errorf("QP %d P_Key index %d", q.config.QPN, index))); err != nil {
					return err
				}
			}
		}
		if err := m.postEventSubtype(9, 7, data); err != nil {
			return err
		}
	}
	if before.LID != after.LID {
		if err := m.postEventSubtype(9, 6, data); err != nil {
			return err
		}
	}
	if before.GUIDs != after.GUIDs || before.SubnetPrefix != after.SubnetPrefix {
		if err := m.postEventSubtype(9, 8, data); err != nil {
			return err
		}
	}
	if before.State != after.State {
		subtype := byte(1)
		if after.State == management.StateActive {
			subtype = 4
		}
		if after.State == management.StateInit {
			subtype = 5
		}
		return m.postEventSubtype(9, subtype, data)
	}
	return nil
}

func (m *Engine) handleInfiniBand() error {
	ib := m.ib
	if ib.link != nil {
		if err := ib.link.Poll(); err != nil {
			return err
		}
		connected := ib.link.Connected()
		if ib.connected != connected {
			ib.faults.reset("connection_change")
			before := ib.port.Snapshot()
			ib.port.SetLink(connected)
			ib.connected = connected
			ib.sessions.reconnect()
			if !connected {
				ib.pending, ib.managementTX = nil, nil
				if err := ib.engine.Disconnect(); err != nil {
					return err
				}
			}
			if err := m.infiniBandPortChanged(before); err != nil {
				return err
			}
		}
	}
	if !m.initialized {
		return nil
	}
	if err := m.pollInfiniBandQueues(); err != nil {
		return err
	}
	if ib.link != nil && ib.connected {
		for budget := 0; budget < 64; budget++ {
			data, ok := m.nextInfiniBandInput()
			if !ok {
				break
			}
			if data == nil {
				continue
			}
			packet, deliver, err := m.receiveInfiniBandSession(data)
			if err != nil {
				if len(data) >= ibSessionHeader && string(data[:8]) == ibSessionMagic && data[8] == ibSessionData {
					m.recordInfiniBandPacket(false, len(data)-ibSessionHeader, true)
				}
				log.Printf("warning: %v", err)
				continue
			}
			if !deliver {
				continue
			}
			m.recordInfiniBandPacket(false, len(data)-ibSessionHeader, false)
			if isInfiniBandSMPRequest(packet) &&
				!(binary.BigEndian.Uint16(packet.Payload[16:18]) == management.AttrSMInfo && ib.port.Snapshot().SMEnabled) {
				if err := m.receiveInfiniBandSMP(packet); err != nil {
					return err
				}
				continue
			}
			if packet.DestinationQPN > 1 && ib.port.Snapshot().State != management.StateActive {
				continue
			}
			if err := ib.engine.Receive(packet); err != nil {
				m.recordInfiniBandPacket(false, len(data)-ibSessionHeader, true)
				log.Printf("warning: %v", err)
			}
		}
	}
	if err := m.drainInfiniBandLoopback(); err != nil {
		return err
	}
	if err := ib.engine.Tick(time.Now()); err != nil {
		return err
	}
	if err := m.drainInfiniBandLoopback(); err != nil {
		return err
	}
	if err := m.drainInfiniBandCompletions(); err != nil {
		return err
	}
	if ib.link == nil || !ib.connected {
		return nil
	}
	for budget := 0; budget < 64; budget++ {
		if ib.pending == nil {
			if ib.sessions.dirty || time.Since(ib.sessions.lastSnapshot) >= 100*time.Millisecond {
				ib.pending = ib.sessions.snapshot()
			} else if len(ib.managementTX) != 0 {
				ib.pending, ib.managementTX = ib.managementTX[0], ib.managementTX[1:]
			} else {
				packet, ok := ib.engine.NextRemotePacket()
				if !ok {
					break
				}
				data, err := marshalInfiniBandSession(packet)
				if err != nil {
					return err
				}
				ib.pending = data
			}
		}
		if !m.currentInfiniBandSession(ib.pending) {
			ib.pending = nil
			continue
		}
		switch result := ib.link.Transmit(ib.pending); result {
		case device.SendQueued:
			if ib.pending[8] == ibSessionData {
				m.recordInfiniBandPacket(true, len(ib.pending)-ibSessionHeader, false)
			}
			ib.pending = nil
		case device.SendFull, device.SendDisconnected:
			return nil
		default:
			return ibFailure("InfiniBand cable rejected a packet", fmt.Errorf("admission result %d", result))
		}
	}
	return nil
}

func (m *Engine) receiveInfiniBandSMP(packet transport.Packet) error {
	if len(m.ib.managementTX)+len(m.ib.localSMP) >= 64 {
		return nil
	} // A dropped SMP is retried by its requester.
	before := m.ib.port.Snapshot()
	if packet.DestinationLID != 0xffff && packet.DestinationLID != before.LID {
		return nil
	}
	if len(packet.Payload) == management.MADSize && packet.Payload[1] == management.ClassDirectedRoute {
		hp, hc := packet.Payload[6], packet.Payload[7]
		// Linux v6.12 drivers/infiniband/core/smi.c, C14-9: an HCA
		// terminates a directed route; it never forwards an intermediate hop.
		if hc >= 64 || hp < hc || hp > hc+1 ||
			hp == hc && binary.BigEndian.Uint16(packet.Payload[34:36]) != 0xffff ||
			hc != 0 && hp == hc+1 && packet.Payload[192+int(hc)] != 1 {
			return nil
		}
	}
	response, err := m.ib.port.HandleMAD(packet.Payload)
	if err != nil {
		log.Printf("warning: %v", err)
	}
	if response == nil {
		return nil
	}
	if response[1] == management.ClassDirectedRoute {
		hp, hc := response[6], response[7]
		if hc != 0 && hp == hc {
			response[192+int(hc)] = 1 // Incoming physical port, C14-9:3.
		}
		// Receive-to-SMA increments hp to hc+1; response transmission then
		// decrements it to hc (C14-13:1). The peer's guest SMI owns the final
		// receive decrement. A one-hop response therefore leaves with hp=1.
		response[6] = hc
	}
	packet.SourceLID, packet.DestinationLID = packet.DestinationLID, packet.SourceLID
	packet.SourceQPN, packet.DestinationQPN = 0, packet.SourceQPN
	packet.SourceGeneration, packet.DestinationGeneration = 1, packet.SourceGeneration
	packet.SourceSMA = true
	packet.Payload = response
	if packet.Local {
		m.ib.localSMP = append(m.ib.localSMP, packet)
		return m.infiniBandPortChanged(before)
	}
	data, err := marshalInfiniBandSession(packet)
	if err != nil {
		return err
	}
	m.ib.managementTX = append(m.ib.managementTX, data)
	return m.infiniBandPortChanged(before)
}
