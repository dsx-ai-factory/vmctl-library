// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

// Package model implements the mlx5 command and event interfaces.
// The wire compatibility reference is upstream Linux v6.12.
package model

import (
	"encoding/binary"
	"errors"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
	sharedfirmware "github.com/NVIDIA/vmctl/devices/mlx5/shared/firmware"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/mpesw"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/multiport"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/pcc"
	portqos "github.com/NVIDIA/vmctl/devices/mlx5/shared/qos"
	"math/bits"
	"sync/atomic"
	"time"

	"github.com/NVIDIA/vmctl/devices/mlx5/shared/command"

	"github.com/NVIDIA/vmctl/devices/mlx5/shared/functioncontrol"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/statistics"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/usage"
	"github.com/NVIDIA/vmctl/internal/diagnostic"
	"github.com/NVIDIA/vmctl/pkg/device"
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

type multiportPeer struct {
	multiportUplink              MultiportUplink
	multiportOwner               uint16
	multiportEpoch               uint64
	peerRoot                     uint32
	peerRootToken, peerRootEpoch uint64
}

type Model struct {
	introspectionCopy  *rdmaQP
	hostCopyCursor     uint32
	introspection      introspectionBackend
	resourceLimits     map[string]uint32
	checkpointVFLink   func(uint16) PacketLink
	checkpointFrozenAt time.Time
	checkpointDPA      *dpa.FrozenProcesses
	multiportForward   *multiportForwarding
	multiport          *mpesw.Controller
	multiportPeer
	multiportOthers                          [4]*multiportPeer
	remoteRootOwner                          uint16
	remoteRootPending                        bool
	multiportVportLag                        bool
	multiportState                           multiport.State
	multiportFDB                             multiport.Backend
	multiportGeneration                      uint64
	preboot                                  prebootState
	connectX9                                bool
	wireAttached, wireUp                     bool
	wireSchedule                             portqos.WireSchedule
	wireRetry                                *time.Timer
	managedWireQueue                         *managedWireQueue
	portQoS                                  portqos.Port
	nvSRIOV                                  bool
	hostVFMax, remoteVFCount, remoteVFNumber uint16
	vfVports                                 [MaxVFs + 1]*vfVport
	vfAdminPublisher                         func(uint16, byte)
	vfMACPublisher                           func(uint16, [6]byte) error
	vfDefaultMAC                             [MaxVFs][6]byte
	vfDefaultGUID                            [MaxVFs]functioncontrol.VFGUIDPolicy
	vfGUIDPublisher                          func(uint16, functioncontrol.VFGUIDPolicy) error
	firmwareStatus                           atomic.Uint64
	firmwareReleaseMetadata                  []sharedfirmware.ReleaseMetadata
	burnedFirmware                           atomic.Pointer[firmwareIdentity]
	firmwareControl                          *sharedfirmware.Controller
	firmware                                 atomic.Pointer[firmwareIdentity]
	vfCount                                  uint16
	vfLimit                                  uint16
	vfEnabled                                [MaxVFs]bool
	vfs                                      [MaxVFs]*Model
	vfInventoryPublisher                     func(uint16)
	sfEvents                                 map[uint16]map[byte]*eventQueue
	parent                                   *Model
	function                                 uint16
	sf                                       *subfunction
	sfSupported                              bool
	sfCount                                  uint16
	sfLogSizeKiB                             uint8
	sfs                                      [MaxSFs]subfunction
	sfInitObserver                           func(int, SFInitSegment)
	pendingSFs                               uint64
	sfC0Pass                                 map[uint16]bool
	hwsLeaves                                map[resourceKey]*hwsLeaf
	hwsArguments                             hwsArgumentRanges
	activeRQT                                usage.Index[*hwsEntry, uint32]
	activeSTCUsage                           usage.Index[stcUse, stcTarget]
	hwsHashScratch                           [44]byte
	ingressRoots                             map[uint16]uint32
	pendingPeerCommands                      map[uint64]*pendingPeerCommand
	rootReplacement                          *flowTable
	remoteRootToken                          uint64
	remoteRoot                               uint32
	remoteRootEpoch                          uint64
	egressRoots                              map[uint16]uint32
	modifyHeaders                            map[uint32]*modifyHeader
	managerC0Pass                            bool
	embedded                                 bool
	plane                                    uint8
	eswitchManager                           bool
	managedHost                              bool
	hostEnabled                              bool
	hostAdmin                                byte
	remoteAdmin                              byte
	hostCVLAN                                cvlanPolicy
	hostAdminPublisher                       func(byte)
	deviceGUID                               uint64
	hostFactoryMAC                           [6]byte
	hostGate                                 func(bool)
	remoteVport                              functioncontrol.VportSnapshot
	remoteVportPresent                       bool
	remoteVportEvents                        [256]byte
	remoteVportPending                       map[byte]*eventQueue
	functionChangePending                    map[byte]*eventQueue
	dpaProcessEvents                         map[uint32]*dpaProcessEvent
	rdmaRetry                                *time.Timer
	roceAddresses                            [128][32]byte
	rdmaQPs                                  map[uint32]*rdmaQP
	nextRDMAQP                               uint32
	// Mailbox storage is owned by this frontend and reused between commands.
	// Input and output stay separate until dispatch and output DMA complete.
	commandTransport command.Transport
	pendingCommand   *pendingCommand
	multiportDriver  bool
	// givenPages holds page addresses the driver gave with MANAGE_PAGES.
	givenPages        []uint64
	counters          ethernetCounters
	vportCounterBase  ethernetCounters
	statistics        *statistics.Collection
	stats             *statistics.Counters
	portChangePending map[byte]*portChange
	linkRateMbps      uint32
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
	pccConfigs        map[uint32]*pccConfigResource
	nextPCCConfigID   uint32
	pccReactionPoint  bool
	pccResponder      *pcc.Responder
	dpaLibraries      map[string][]byte
	dpaProcesses      *dpa.Processes
	dpaUARs           map[uint32]dpaOutboxResource
	dpaOutboxes       map[uint32]dpaOutboxResource
	nextDPAUARID      uint32
	nextDPAOutboxID   uint32
	dpaThreads        map[uint32]dpaThreadResource
	nextDPAThreadID   uint32
	dpaWindows        map[uint32]dpaWindowResource
	nextDPAWindowID   uint32
	dpaProcessIDs     map[uint32]dpa.Handle
	nextDPAProcessID  uint32
	cqs               map[uint32]*completionQueue
	objects           map[resourceKey]*nicObject
	nextNICIDs        map[uint16]uint32
	started           time.Time
	// ResourceTrace observes opt-in resource lifecycle diagnostics; nil disables it.
	ruleTrace           *ruleTraceLog
	steeringTrace       *steeringTraceConfig
	activeSteeringTrace *PacketSteeringTrace
	ResourceTrace       func(format string, args ...any)
	ResourceTraceAll    bool // Include successful commands at debug level.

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
	toolsContexts       map[uint16]bool
	userMemory          map[uint32]*userMemory
}

// New constructs the BlueField-4 model profile.
func New(memory device.Memory) (*Model, error) { return newModel(memory, false) }

// NewConnectX9 constructs the ConnectX-9 model profile. Profile selection is
// immutable and inherited by child functions.
func NewConnectX9(memory device.Memory) (*Model, error) { return newModel(memory, true) }

func newModel(memory device.Memory, connectX9 bool) (*Model, error) {
	if memory == nil {
		return nil, &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "mlx5 model requires guest DMA"}
	}
	m := &Model{connectX9: connectX9, memory: memory, started: time.Now(), portQoS: portqos.NewPort()}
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
	case 0xf0014: // Read-only hardware identity used by the MFT CR-space mapping.
		value = 0x224
	case 0x1fc:
		if !available || m.firmwareStatus.Load()&1 != 0 {
			value |= 1 << 31
		}

		if m.embedded {
			value |= 1 << 23
		} // ECPU in the initialization segment.

	case 0x00:
		if fw := m.firmwareIdentity(); fw != nil {
			value = uint32(fw.minor)<<16 | uint32(fw.major)
		}
	case 0x04:
		value = 5 << 16
		if fw := m.firmwareIdentity(); fw != nil {
			value |= uint32(fw.sub)
		}
	case 0x1000, 0x1004:
		// Linux mlx5_init_seg internal_timer_h/l. Match the PCC clock
		// frequency; readers use high-low-high to handle 32-bit rollover.
		if m.pccReactionPoint && m.sf == nil {
			ticks := uint64(time.Since(m.started).Microseconds())
			value = uint32(ticks)
			if offset == 0x1000 {
				value = uint32(ticks >> 32)
			}
		}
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

	if m.preboot.Active {
		m.prebootDoorbell(offset, value, size)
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
		m.cancelPendingCommand()
		m.queue = uint64(word)<<32 | m.queue&0xffffffff
		m.publishOwnSFInitSegment()

	case commandAddressLow:
		m.cancelPendingCommand()
		m.queue = m.queue&0xffffffff00000000 | uint64(word&0xfffff000)
		m.publishOwnSFInitSegment()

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
	m.releaseIntrospectionCopy()
	m.hostCopyCursor = 0
	m.resetMultiport()
	m.preboot = prebootState{}
	m.discardManagedWireQueue()
	m.wireUp = false
	m.wireSchedule.Reset()
	if m.wireRetry != nil {
		m.wireRetry.Stop()
		m.wireRetry = nil
	}
	m.remoteVFCount = 0
	m.vfVports = [MaxVFs + 1]*vfVport{}
	for _, vf := range m.vfs {
		if vf != nil {
			vf.Reset()
		}
	}
	m.vfEnabled = [MaxVFs]bool{}
	m.vfDefaultMAC = [MaxVFs][6]byte{}
	m.vfDefaultGUID = [MaxVFs]functioncontrol.VFGUIDPolicy{}
	m.publishVFInventory()
	if m.firmwareControl != nil {
		m.firmwareControl.Reset()
	}
	for i := range m.sfs {
		if child := m.sfs[i].model; child != nil {
			child.Reset()
		}
	}
	m.sfs = [MaxSFs]subfunction{}
	m.discardLinkPackets()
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
	m.portQoS = portqos.NewPort()
	m.resetResources()
	m.publishOwnSFInitSegment()
	for i := range m.sfs {
		m.publishSFInitSegment(i)
	}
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
	if m.pendingPeerCommands[address] != nil {
		return nil
	}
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
	if m.pendingCommand != nil {
		if m.pendingCommand.address == address {
			return nil
		}
		op := binary.BigEndian.Uint16(descriptor[16:18])
		if op == 0x840 || op == 0x843 || op == 0x844 || op == 0x845 {
			// Preserve one outstanding lifecycle operation; another slot is busy.
			return m.finishCommand(address, &descriptor, 6, completionEQs)
		}
	}
	original := descriptor
	status, err := m.command(&descriptor)
	if errors.Is(err, command.ErrPending) {
		m.pendingCommand = &pendingCommand{address: address, queue: m.queue, descriptor: original, completionEQs: completionEQs, deadline: time.Now().Add(5 * time.Second)}
		for id, eq := range m.eqs {
			if id >= 1 && id <= 32 && completionEQs&(uint32(1)<<(id-1)) != 0 {
				m.pendingCommand.eqs[id-1] = eq
			}
		}
		if m.notifier != nil {
			m.notifier.Notify()
		}
		return nil
	}
	var pending *command.Pending
	if errors.As(err, &pending) {
		if m.pendingPeerCommands == nil {
			m.pendingPeerCommands = make(map[uint64]*pendingPeerCommand)
		}
		m.pendingPeerCommands[address] = &pendingPeerCommand{pending: pending, descriptor: &descriptor, eqs: completionEQs}
		return nil
	}
	if err != nil {
		// If the descriptor remains writable, release it with a firmware delivery
		// error. If it does not, retain HW ownership and let the driver time out.
		return errors.Join(err, m.complete(address, &descriptor, 6))
	}
	return m.finishCommand(address, &descriptor, status, completionEQs)
}

func (m *Model) finishCommand(address uint64, descriptor *[commandStride]byte, status byte, completionEQs uint32) error {
	if err := m.complete(address, descriptor, status); err != nil {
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
