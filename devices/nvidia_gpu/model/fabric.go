// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package model

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"sync"
)

// The GPU fabric link protocol (FABRIC.md).
const (
	FabricEtherType = 0x88B5
	fabricVersion   = 1
	fabricHello     = 1
	fabricState     = 2
	fabricPayload   = 46
	ethernetHeader  = 14
)

var fabricMagic = []byte("NVFB")

// Fabric states, numbered as NVML numbers nvmlGpuFabricState_t.
const (
	FabricNotStarted uint8 = 1
	FabricInProgress uint8 = 2
	FabricCompleted  uint8 = 3
)

// FabricInfo is what the fabric tells a GPU: its state, the NVLink domain
// as cluster UUID, and its partition as clique ID.
type FabricInfo struct {
	State       uint8
	CliqueID    uint32
	ClusterUUID [16]byte
}

// Detached is a GPU's fabric state before the switch has told it anything.
var Detached = FabricInfo{State: FabricNotStarted}

// LinkMAC is the locally administered unicast MAC a GPU uses on its link,
// derived from its fabric GUID so it is stable across restarts.
func LinkMAC(fabricGUID uint64) [6]byte {
	var mac [6]byte
	var guid [8]byte
	binary.BigEndian.PutUint64(guid[:], fabricGUID)
	mac[0] = 0x02
	copy(mac[1:], guid[3:])
	return mac
}

// HelloFrame is the frame a GPU sends to ask the switch for its state.
func HelloFrame(source [6]byte, fabricGUID uint64) []byte {
	frame := make([]byte, ethernetHeader+fabricPayload)
	copy(frame[0:6], []byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff})
	copy(frame[6:12], source[:])
	binary.BigEndian.PutUint16(frame[12:14], FabricEtherType)
	payload := frame[ethernetHeader:]
	copy(payload[0:4], fabricMagic)
	payload[4], payload[5] = fabricVersion, fabricHello
	binary.BigEndian.PutUint64(payload[8:16], fabricGUID)
	return frame
}

// ParseState reads a state frame addressed to the GPU with fabricGUID. It
// reports why any other frame is not one, so a caller can count mismatches.
func ParseState(frame []byte, fabricGUID uint64) (FabricInfo, error) {
	if len(frame) < ethernetHeader+44 {
		return FabricInfo{}, fmt.Errorf("frame too short for a fabric state: %d bytes", len(frame))
	}
	if binary.BigEndian.Uint16(frame[12:14]) != FabricEtherType {
		return FabricInfo{}, fmt.Errorf("not a fabric frame: EtherType %#04x", binary.BigEndian.Uint16(frame[12:14]))
	}
	payload := frame[ethernetHeader:]
	if !bytes.Equal(payload[0:4], fabricMagic) {
		return FabricInfo{}, fmt.Errorf("fabric frame has the wrong magic: %q", payload[0:4])
	}
	if payload[4] != fabricVersion {
		return FabricInfo{}, fmt.Errorf("unsupported fabric protocol version\n  expected: %d\n  actual: %d", fabricVersion, payload[4])
	}
	if payload[5] != fabricState {
		return FabricInfo{}, fmt.Errorf("fabric frame is not a state: kind %d", payload[5])
	}
	if guid := binary.BigEndian.Uint64(payload[8:16]); guid != fabricGUID {
		return FabricInfo{}, fmt.Errorf("fabric state is for another GPU\n  expected fabric GUID: %#016x\n  actual: %#016x", fabricGUID, guid)
	}
	info := FabricInfo{State: payload[20], CliqueID: binary.BigEndian.Uint32(payload[24:28])}
	copy(info.ClusterUUID[:], payload[28:44])
	if info.State < FabricNotStarted || info.State > FabricCompleted {
		return FabricInfo{}, fmt.Errorf("fabric state is out of range: %d", info.State)
	}
	return info, nil
}

// Fabric holds one GPU's fabric state and counts its changes, so the guest
// driver can notice them by polling the generation.
type Fabric struct {
	mu         sync.Mutex
	info       FabricInfo
	generation uint32
	received   bool
}

// NewFabric returns a GPU's fabric state before the switch has spoken.
func NewFabric() *Fabric { return &Fabric{info: Detached} }

// Apply records state from the switch and reports whether it changed.
func (f *Fabric) Apply(info FabricInfo) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.received = true
	if info == f.info {
		return false
	}
	f.info = info
	f.generation++
	return true
}

// Snapshot is the current state and its generation.
func (f *Fabric) Snapshot() (FabricInfo, uint32) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.info, f.generation
}

// Received reports whether the switch has sent any state since the last
// ForgetReceived.
func (f *Fabric) Received() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.received
}

// ForgetReceived makes the GPU ask the switch again, after a reset.
func (f *Fabric) ForgetReceived() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.received = false
}

// Blank discards fabric observations for an explicitly reset-on-restore GPU.
// Stable GPU identity and the caller's register binding remain unchanged.
func (f *Fabric) Blank() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.info, f.generation, f.received = Detached, 0, false
}
