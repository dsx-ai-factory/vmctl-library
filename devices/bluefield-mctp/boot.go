// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package main

import (
	"crypto/rand"
	"log"

	"github.com/NVIDIA/vmctl/pkg/device"
	"github.com/NVIDIA/vmctl/pkg/device/native"
)

// bootPort models the firmware service used by the stock mlxbf-bootctl driver.
const (
	bootServiceUID uint32 = 0x8200ff01
	bootOSUp       uint32 = 0x82000014
)

type bootPort struct {
	peers   device.Peers
	state   byte
	locked  bool
	index   uint64
	scratch [128]uint64
	bootID  [16]byte
}

func (b *bootPort) firmware(id uint32, _ [7]uint64) [4]uint64 {
	switch id {
	case bootServiceUID:
		return [4]uint64{0x89c036b4, 0x11e6e7d7, 0x1a009787, 0xc4bf00ca}
	case bootOSUp:
		b.state = 5
		b.publish()
		return [4]uint64{}
	default:
		return [4]uint64{^uint64(0)}
	}
}

func (b *bootPort) read(offset uint64, size uint32) uint64 {
	if size != 8 {
		return 0
	}
	switch offset {
	case 0x2000:
		if b.locked {
			return 1
		}
		b.locked = true
	case 0x3000:
		return b.index
	case 0x3010:
		value := b.scratch[b.index]
		b.advance()
		return value
	}
	return 0
}

func (b *bootPort) advance() {
	b.index = (b.index + 1) % uint64(len(b.scratch))
}

func (b *bootPort) write(offset, value uint64, size uint32) {
	if size != 8 {
		return
	}
	switch offset {
	case 0x2000:
		b.locked = false
	case 0x3000:
		b.index = value % uint64(len(b.scratch))
	case 0x3010:
		b.scratch[b.index] = value
		b.advance()
	}
}

func (b *bootPort) reset() {
	*b = bootPort{peers: b.peers}
	rand.Read(b.bootID[:])
	b.publish()
}

func (b *bootPort) publish() {
	for _, peer := range b.peers.List() {
		if peer.Port == "bios" && peer.Connected {
			b.peers.TrySend(peer.ID, b.bootID[:])
		}
		if peer.Port == "ncsi" && peer.Connected {
			b.peers.TrySend(peer.ID, []byte{b.state})
		}
	}
}

func setupBoot(s *native.Setup) error {
	b := &bootPort{peers: s.Peers()}
	rand.Read(b.bootID[:])
	if err := s.PCI(device.PCIIdentity{VendorID: 0x1af4, DeviceID: 0x10f5, ClassID: 0x0880, Revision: 1}); err != nil {
		return err
	}
	if err := s.BAR(16384, b.read, b.write); err != nil {
		return err
	}
	if err := s.ArmPlatform(device.ArmPlatform{
		Name: "BFCT", HID: "MLNXBF04", Base: 0x0b000000, Regions: 4, PlatformBus: true,
		Functions: []uint32{bootServiceUID, bootOSUp},
	}, b.firmware); err != nil {
		return err
	}
	if err := s.NoInterrupts(); err != nil {
		return err
	}
	if _, err := s.OnEvent(func() error {
		// A BMC reset requests a fresh snapshot. Drain requests so the peer
		// notification queue does not retain stale work.
		for range 64 {
			if _, ok := b.peers.TryReceive(); !ok {
				break
			}
		}
		b.publish()
		return nil
	}); err != nil {
		return err
	}
	if err := s.OnReset(b.reset); err != nil {
		return err
	}
	return s.Attach()
}

func (e *endpoint) bootState() byte { return byte(e.osState.Load()) }

// The subscription worker exclusively consumes peer messages; I2C callbacks
// read only the atomic state and never wait on the peer transport.
func (e *endpoint) watchBootState(changes <-chan struct{}) {
	for range changes {
		// Notifications coalesce, so continue after a full batch even if
		// there is no new notification. Check for closure between batches.
		for e.refreshBootState() {
			select {
			case _, ok := <-changes:
				if !ok {
					return
				}
			default:
			}
		}
	}
}

// refreshBootState returns true if another batch may be waiting.
func (e *endpoint) refreshBootState() bool {
	connected := make(map[device.PeerID]bool)
	for _, peer := range e.peers.List() {
		if peer.Port == "boot" && peer.Connected {
			connected[peer.ID] = true
		}
	}
	if len(connected) != 1 {
		e.setBootState(0xff)
		connected = nil
	}
	for range 64 {
		message, ok := e.peers.TryReceive()
		if !ok {
			return false
		}
		if connected[message.From] && len(message.Data) == 1 && (message.Data[0] == 0 || message.Data[0] == 5) {
			e.setBootState(message.Data[0])
		}
	}
	return true
}

func (e *endpoint) setBootState(state byte) {
	previous := e.osState.Swap(uint32(state))
	if previous != uint32(state) {
		log.Printf("nico-mctp: observed DPU boot state %d", state)
	}
}
