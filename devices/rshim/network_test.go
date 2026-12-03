// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package main

import (
	"errors"
	"github.com/NVIDIA/vmctl/devices/rshim/endpoint"
	"github.com/NVIDIA/vmctl/devices/rshim/frontend"
	"github.com/NVIDIA/vmctl/devices/rshim/model"
	"github.com/NVIDIA/vmctl/pkg/device"
	"testing"
)

type onceNetworkProvider struct {
	calls   int
	network device.PacketNetwork
}

func (p *onceNetworkProvider) Network(device.Notifier) (device.PacketNetwork, error) {
	p.calls++
	if p.calls > 1 {
		return nil, errors.New("device network is already open")
	}
	return p.network, nil
}

type testPacketNetwork struct{}

func (*testPacketNetwork) TryTransmit([]byte) bool    { return true }
func (*testPacketNetwork) TryReceive() ([]byte, bool) { return nil, false }
func (*testPacketNetwork) Errors() <-chan error       { return nil }
func (*testPacketNetwork) Reset()                     {}

func TestCheckpointResumeRetainsAttachmentNetwork(t *testing.T) {
	for _, network := range []device.PacketNetwork{nil, &testPacketNetwork{}} {
		provider := &onceNetworkProvider{network: network}
		open := attachmentNetwork(provider, nil)
		start := func() error {
			got, err := open()
			if err != nil {
				return err
			}
			if got != network {
				t.Fatal("network changed")
			}
			return nil
		}
		if err := start(); err != nil {
			t.Fatal(err)
		}
		board := model.New("test")
		c := rshimCheckpoint{board: board, frontend: frontend.New(board), stream: &endpoint.StreamState{}, start: start, stop: func() {}}
		for range 3 {
			if err := c.Freeze(t.Context()); err != nil {
				t.Fatal(err)
			}
			if err := c.Resume(t.Context()); err != nil {
				t.Fatal(err)
			}
		}
		if provider.calls != 1 {
			t.Fatalf("opened network %d times", provider.calls)
		}
	}
}
