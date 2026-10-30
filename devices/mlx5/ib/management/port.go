// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

// Package management implements the single-port HCA's subnet management agent.
// Wire offsets follow Linux v6.12 include/rdma/ib_smi.h and ib_mad.h. It does
// not route MADs, run a subnet manager, or access guest memory. Its caller owns
// serialization, packet routing, and port-change notification.
package management

import (
	"encoding/binary"
	"fmt"

	"github.com/nvidia-dev/vmctl/internal/diagnostic"
)

const (
	MADSize       = 256
	PKeyCapacity  = 128
	GIDCapacity   = 8
	DefaultPKey   = uint16(0xffff)
	DefaultPrefix = uint64(0xfe80000000000000)

	StateDown   = uint8(1)
	StateInit   = uint8(2)
	StateArmed  = uint8(3)
	StateActive = uint8(4)

	PhysicalPolling  = uint8(2)
	PhysicalDisabled = uint8(3)
	PhysicalLinkUp   = uint8(5)
	MTU4096          = uint8(5)

	ClassLIDRouted      = uint8(0x01)
	ClassDirectedRoute  = uint8(0x81)
	MethodGet           = uint8(0x01)
	MethodSet           = uint8(0x02)
	MethodGetResponse   = uint8(0x81)
	AttrNodeDescription = uint16(0x0010)
	AttrNodeInfo        = uint16(0x0011)
	AttrGUIDInfo        = uint16(0x0014)
	AttrPortInfo        = uint16(0x0015)
	AttrPKeyTable       = uint16(0x0016)
	AttrSMInfo          = uint16(0x0020)

	StatusBadVersion        = uint16(0x0004)
	StatusUnsupportedMethod = uint16(0x0008)
	StatusUnsupportedAttr   = uint16(0x000c)
	StatusInvalidField      = uint16(0x001c)
	DirectionResponse       = uint16(0x8000)

	capSM         = uint32(1 << 1)
	capSystemGUID = uint32(1 << 11)
)

// Config is immutable board identity. The caller persists it outside VM disks.
// VendorID is the 24-bit IB vendor ID, not the PCI vendor ID.
type Config struct {
	NodeGUID    uint64
	PortGUID    uint64
	SystemGUID  uint64
	VendorID    uint32
	DeviceID    uint16
	Revision    uint32
	Description string
}

// Snapshot is a value copy, so callers cannot mutate port state through it.
// MTU is the IB enumeration (1=256 bytes through 5=4096 bytes).
type Snapshot struct {
	NodeGUID, PortGUID, SystemGUID uint64
	SubnetPrefix                   uint64
	LID, SMLID                     uint16
	State, PhysicalState, MTU      uint8
	SML, SubnetTimeout             uint8
	SMEnabled, Connected           bool
	PKeys                          [PKeyCapacity]uint16
	GUIDs                          [GIDCapacity]uint64
	Description                    [64]byte
}

// SMInfo is state supplied by an actual local subnet manager. The SMA never
// elects itself or synthesizes the manager's state/activity counter.
type SMInfo struct {
	GUID     uint64
	Key      uint64
	Activity uint32
	Priority uint8
	State    uint8
}

type Port struct {
	identity Config
	state    Snapshot
	sm       *SMInfo
	// PortInfo fields accepted from the SM, without simulating physical timing.
	linkDownDefault  uint8
	vlStallLife      uint8
	initType         uint8
	clientReregister bool
}

func New(config Config) (*Port, error) {
	if config.NodeGUID == 0 || config.PortGUID == 0 {
		return nil, invalid("InfiniBand identity requires nonzero GUIDs", "node GUID", fmt.Sprintf("%016x", config.NodeGUID), "port GUID", fmt.Sprintf("%016x", config.PortGUID))
	}
	if config.DeviceID == 0 {
		return nil, invalid("InfiniBand identity requires a device ID", "device ID", "0")
	}
	if config.VendorID > 0xffffff {
		return nil, invalid("InfiniBand vendor ID exceeds 24 bits", "vendor ID", fmt.Sprintf("%#x", config.VendorID))
	}
	if len(config.Description) > 64 {
		return nil, invalid("InfiniBand node description is too long", "description bytes", fmt.Sprint(len(config.Description)), "maximum bytes", "64")
	}
	if config.SystemGUID == 0 {
		config.SystemGUID = config.NodeGUID
	}
	if config.VendorID == 0 {
		config.VendorID = 0x02c9 // Mellanox IB vendor ID.
	}
	if config.Description == "" {
		config.Description = "vmctl InfiniBand HCA"
	}
	p := &Port{identity: config}
	p.Reset()
	return p, nil
}

func (p *Port) Snapshot() Snapshot { return p.state }

// Reset discards the subnet configuration while retaining board identity. A
// connected cable returns to INIT and still requires SM configuration/activation.
func (p *Port) Reset() {
	connected := p.state.Connected
	p.state = Snapshot{
		NodeGUID: p.identity.NodeGUID, PortGUID: p.identity.PortGUID,
		SystemGUID: p.identity.SystemGUID, SubnetPrefix: DefaultPrefix,
		State: StateDown, PhysicalState: PhysicalPolling, MTU: MTU4096,
		SubnetTimeout: 18,
	}
	p.state.PKeys[0] = DefaultPKey
	p.state.GUIDs[0] = p.identity.PortGUID
	copy(p.state.Description[:], p.identity.Description)
	p.sm = nil
	p.linkDownDefault = PhysicalPolling
	p.vlStallLife = 0
	p.initType = 0
	p.clientReregister = false
	p.SetLink(connected)
}

// SetLink reflects cable membership. Repeating the same value does not reset an
// active port. Link loss invalidates activation; reconnection requires a resweep.
func (p *Port) SetLink(connected bool) {
	if p.state.Connected == connected {
		return
	}
	p.state.Connected = connected
	if p.state.PhysicalState == PhysicalDisabled {
		p.state.State = StateDown
		return
	}
	if connected {
		p.state.State, p.state.PhysicalState = StateInit, PhysicalLinkUp
	} else {
		p.state.State, p.state.PhysicalState = StateDown, PhysicalPolling
	}
}

func (p *Port) SetSMEnabled(enabled bool) {
	p.state.SMEnabled = enabled
	if !enabled {
		p.sm = nil
	}
}

func (p *Port) SetSMInfo(info SMInfo) error {
	if info.GUID != p.state.PortGUID || info.Priority > 15 || info.State > 3 {
		return invalid("Invalid local InfiniBand subnet-manager state", "SM GUID", fmt.Sprintf("%016x", info.GUID), "port GUID", fmt.Sprintf("%016x", p.state.PortGUID), "priority", fmt.Sprint(info.Priority), "state", fmt.Sprint(info.State))
	}
	if !p.state.SMEnabled {
		return invalid("InfiniBand port is not registered as a subnet manager", "port GUID", fmt.Sprintf("%016x", p.state.PortGUID))
	}
	p.sm = &info
	return nil
}

func (p *Port) PKey(index uint16) (uint16, error) {
	if index >= PKeyCapacity {
		return 0, invalid("InfiniBand P_Key index is out of range", "index", fmt.Sprint(index), "entries", fmt.Sprint(PKeyCapacity))
	}
	return p.state.PKeys[index], nil
}

func (p *Port) GID(index uint16) ([16]byte, error) {
	var gid [16]byte
	if index >= GIDCapacity {
		return gid, invalid("InfiniBand GID index is out of range", "index", fmt.Sprint(index), "entries", fmt.Sprint(GIDCapacity))
	}
	if p.state.GUIDs[index] != 0 {
		binary.BigEndian.PutUint64(gid[:8], p.state.SubnetPrefix)
		binary.BigEndian.PutUint64(gid[8:], p.state.GUIDs[index])
	}
	return gid, nil
}

// PartitionMatches requires a nonzero matching partition and at least one full
// member. Two limited members cannot communicate even if the partition matches.
func PartitionMatches(local, remote uint16) bool {
	return local&0x7fff != 0 && local&0x7fff == remote&0x7fff && (local|remote)&0x8000 != 0
}

func invalid(summary string, fields ...string) error {
	err := &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: summary}
	for i := 0; i+1 < len(fields); i += 2 {
		err.Fields = append(err.Fields, diagnostic.Field{Label: fields[i], Value: fields[i+1]})
	}
	return err
}
