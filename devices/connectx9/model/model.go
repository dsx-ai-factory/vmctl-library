// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

// Package model implements the mlx5 command and event interfaces.
// The wire compatibility reference is upstream Linux v6.12.
package model

import (
	"encoding/binary"
	"errors"
	"math/bits"
	"time"

	"github.com/nvidia-dev/vmctl/shared/mlx5/command"

	"github.com/nvidia-dev/vmctl/internal/diagnostic"
	"github.com/nvidia-dev/vmctl/pkg/device"
	"github.com/nvidia-dev/vmctl/shared/mlx5/functioncontrol"
	"github.com/nvidia-dev/vmctl/shared/mlx5/statistics"
)

const (
	BARSize            = 1 << 20
	commandAddressHigh = 0x10
	commandAddressLow  = 0x14
	commandDoorbell    = 0x18
	commandSlots       = 32
	commandStride      = 64
	maxCommandSize     = 64 << 10
)

type Model struct {
	ingressRoots          map[uint16]uint32
	modifyHeaders         map[uint32]*ingressMetadata
	managerC0Pass         bool
	embedded              bool
	plane                 uint8
	eswitchManager        bool
	managedHost           bool
	hostEnabled           bool
	hostAdmin             byte
	remoteAdmin           byte
	hostCVLAN             cvlanPolicy
	hostAdminPublisher    func(byte)
	deviceGUID            uint64
	hostFactoryMAC        [6]byte
	hostGate              func(bool)
	remoteVport           functioncontrol.VportSnapshot
	remoteVportPresent    bool
	remoteVportEvents     [256]byte
	remoteVportPending    map[byte]*eventQueue
	functionChangePending map[byte]*eventQueue
	rdmaRetry             *time.Timer
	roceAddresses         [128][32]byte
	rdmaQPs               map[uint32]*rdmaQP
	nextRDMAQP            uint32
	// Mailbox storage is owned by this frontend and reused between commands.
	// Input and output stay separate until dispatch and output DMA complete.
	commandTransport command.Transport
	// givenPages holds page addresses the driver gave with MANAGE_PAGES.
	givenPages        []uint64
	counters          ethernetCounters
	vportCounterBase  ethernetCounters
	statistics        *statistics.Collection
	stats             *statistics.Counters
	portChangePending map[byte]*portChange
	port              portState
	resourceLife      map[resourceKey]*resourceLifetime
	retiredSlots      map[resourceKey]bool
	flowCounters      map[uint32]*flowCounter
	meters            map[uint32]*meterObject
	tables            map[uint32]*flowTable
	rootTable         uint32
	txRoot            uint32
	fdbRoot           uint32
	managedHostLink   PacketLink
	managedUplink     PacketLink
	notifier          device.Notifier
	completionRetry   *time.Timer
	dispatching       bool
	ready             []packetWork
	packetDMA         *packetDMAScratch
	receiveVLAN       []byte
	readyBuffer       []packetWork // retains the allocation while ready advances
	queued            map[packetWork]bool
	blocked           map[packetWork]waitReason
	link              PacketLink
	mkeys             map[uint32][]byte
	mkeyPages         map[uint32][]uint64
	registeredKeys    map[uint32]*registeredKey
	cqs               map[uint32]*completionQueue
	objects           map[resourceKey]*nicObject
	nextNICIDs        map[uint16]uint32
	started           time.Time
	// ResourceTrace observes opt-in resource lifecycle diagnostics; nil disables it.
	ResourceTrace    func(format string, args ...any)
	ResourceTraceAll bool // Include successful commands at debug level.

	// CaptureAttachment identifies the owning native attachment in opt-in captures.
	CaptureAttachment string

	// Trace observes bounded command metadata; nil disables tracing.
	Trace               func(opcode, modifier uint16, input []byte, outputSize int, status byte)
	memory              device.Memory
	queue               uint64
	enabled             bool
	issi                uint16
	initialized         bool
	hostEndian          byte
	caps                [256]byte
	nodeDescription     [64]byte
	resources           map[resourceKey]bool
	resourceOwners      map[resourceKey]uint16
	qCounters           map[uint32]bool
	qCounterOutOfBuffer map[uint32]uint64
	eqs                 map[byte]*eventQueue
	pending             uint64
	pendingHigh         [3]uint64
	userContexts        map[uint16]bool
	userMemory          map[uint32]*userMemory
}

func New(memory device.Memory) (*Model, error) {
	if memory == nil {
		return nil, &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "mlx5 model requires guest DMA"}
	}
	m := &Model{memory: memory, started: time.Now()}
	m.resetResources()
	return m, nil
}

func (m *Model) Read(offset uint64, size uint32) uint64 {
	if size != 4 || offset%4 != 0 || offset >= BARSize {
		return 0
	}
	available := m.functionAvailable()
	var value uint32
	switch offset {
	case 0x1fc:
		if !available {
			value |= 1 << 31
		}

		if m.embedded {
			value |= 1 << 23
		} // ECPU in the initialization segment.

	case 0x04:
		value = 5 << 16 // command interface revision, not a claimed firmware release
	case 0x1010:
		value = uint32((time.Since(m.started) / time.Second) & 0xffffffff)
	case commandAddressHigh:
		value = uint32(m.queue >> 32)
	case commandAddressLow:
		value = uint32(m.queue&0xffffffff) | 0x56 // log2(32 entries), log2(64-byte stride)
	}
	return uint64(bits.ReverseBytes32(value))
}

func (m *Model) Write(offset, value uint64, size uint32) error {
	if (size != 4 && size != 8) || offset%uint64(size) != 0 || offset >= BARSize {
		return nil
	}

	word := bits.ReverseBytes32(uint32(value & 0xffffffff))
	PageShift := uint(12 + get(m.caps[:], "cmd_hca_cap", "log_uar_page_sz"))
	if offset >= 8192 {
		doorbell := offset & ((1 << PageShift) - 1)
		uar := uint32((offset >> PageShift) & 0xffffffff)
		if m.resourceRetired(resourceKey{0x802, uar}) {
			return nil
		}
		if size == 4 && (doorbell == 0x40 || doorbell == 0x48) {
			m.armEQ(uar, word, doorbell == 0x40)
		}
		if size == 8 && doorbell == 0x20 {
			var db [8]byte
			binary.LittleEndian.PutUint64(db[:], value)
			return m.armCQ(uar, db)
		}
		if size == 4 && doorbell >= 0x800 && doorbell < 0x1000 && doorbell%0x100 == 4 {
			m.ringSQ(uar, word>>8)
		}
		// Each BlueFlame half begins with the WQE control segment.
		if size == 8 && doorbell >= 0x800 && doorbell < 0x1000 && doorbell%0x100 == 0 {
			var db [8]byte
			binary.LittleEndian.PutUint64(db[:], value)
			m.ringSQ(uar, binary.BigEndian.Uint32(db[4:])>>8)
		}
		return nil
	}
	if size != 4 {
		return nil
	}
	switch offset {
	case commandAddressHigh:
		m.queue = uint64(word)<<32 | m.queue&0xffffffff

	case commandAddressLow:
		m.queue = m.queue&0xffffffff00000000 | uint64(word&0xfffff000)

	case commandDoorbell:
		var result error
		for slot := range commandSlots {
			if word&(uint32(1)<<slot) != 0 {
				result = errors.Join(result, m.execute(m.queue+uint64(slot*commandStride)))
			}
		}
		return result
	}
	return nil
}

func (m *Model) Reset() {
	m.remoteVportPresent = false
	if m.embedded {
		m.setHostGate(false)
	}
	if m.rdmaRetry != nil {
		m.rdmaRetry.Stop()
		m.rdmaRetry = nil
	}
	if m.completionRetry != nil {
		m.completionRetry.Stop()
		m.completionRetry = nil
	}
	m.queue, m.issi, m.enabled, m.initialized = 0, 0, false, false
	m.resetResources()
}

func dmaFailure(operation string, cause error) error {
	var transportError *command.DMAError
	if errors.As(cause, &transportError) {
		operation, cause = transportError.Operation, transportError.Cause
	}
	return &diagnostic.Error{Code: diagnostic.CodeUnavailable, Summary: "mlx5 command DMA failed",
		Fields: []diagnostic.Field{{Label: "operation", Value: operation}}, Cause: cause}
}

func (m *Model) execute(address uint64) error {
	var descriptor [commandStride]byte
	if err := m.memory.Read(address, descriptor[:]); err != nil {
		return dmaFailure("read command descriptor", err)
	}
	if descriptor[63]&1 == 0 {
		return nil // software owns this entry; duplicate doorbells are inert
	}

	var completionEQs uint32
	for id, eq := range m.eqs {
		if eq.mask[0]&(1<<10) != 0 {
			completionEQs |= uint32(1) << (id - 1)
		}
	}
	status, err := m.command(&descriptor)
	if err != nil {
		// If the descriptor remains writable, release it with a firmware delivery
		// error. If it does not, retain HW ownership and let the driver time out.
		return errors.Join(err, m.complete(address, &descriptor, 6))
	}
	if err := m.complete(address, &descriptor, status); err != nil {
		return err
	}
	var data [32]byte
	binary.BigEndian.PutUint32(data[:4], uint32(1)<<uint((address-m.queue)/commandStride))
	for id := byte(1); id <= 32; id++ {
		if eq := m.eqs[id]; eq != nil && completionEQs&(uint32(1)<<(id-1)) != 0 {
			if err := m.emitEvent(eq, 0x0a, 0, data); err != nil {
				return err
			}
		}
	}
	return nil
}

func (m *Model) complete(address uint64, descriptor *[commandStride]byte, status byte) error {
	m.commandTransport.Memory = m.memory
	if err := m.commandTransport.Complete(address, descriptor, status); err != nil {
		return dmaFailure("complete command", err)
	}
	return nil
}
func (m *Model) command(d *[commandStride]byte) (byte, error) {
	m.commandTransport.Memory, m.commandTransport.Queue = m.memory, m.queue
	status, err := m.commandTransport.Command(d, m.dispatch)
	var transportError *command.DMAError
	if errors.As(err, &transportError) {
		return status, dmaFailure("command transport", err)
	}
	return status, err
}
