// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"testing"

	"github.com/nvidia-dev/vmctl/pkg/device"
)

type discardableTestLink struct{ testLink }

func (l *discardableTestLink) Discard() { l.rx = nil }

func TestHostGateFlapDiscardsPFAndVFPackets(t *testing.T) {
	host, dpu, hp, dp := hostFunctionPair(t)
	host.enabled, host.initialized = true, true
	dpu.enabled, dpu.initialized = true, true
	host.vfEnabled[0] = true
	vf, err := host.NewVF(0, host.memory)
	if err != nil {
		t.Fatal(err)
	}
	defer vf.Close()
	exchangeHostFunctions(t, host, dpu, 3)
	pfLink := &discardableTestLink{testLink{rx: [][]byte{ethernetFrame()}}}
	vfLink := &discardableTestLink{testLink{rx: [][]byte{ethernetFrame()}}}
	host.SetPacketLink(pfLink)
	vf.SetPacketLink(vfLink)
	for _, state := range []byte{0, 1} {
		frame := hostFrame(4)
		frame[9] = state
		if dp.TrySend(hp.id, frame) != device.SendQueued {
			t.Fatal("gate policy send failed")
		}
	}
	if err := host.handleHostFunctions(); err != nil {
		t.Fatal(err)
	}
	if len(pfLink.rx) != 0 || len(vfLink.rx) != 0 {
		t.Fatal("host gate flap retained packets")
	}
}

func TestPFLinkFlapDiscardsBeforeVFCallback(t *testing.T) {
	host, _, _, _ := hostFunctionPair(t)
	host.enabled, host.initialized = true, true
	host.vfEnabled[0] = true
	vf, err := host.NewVF(0, host.memory)
	if err != nil {
		t.Fatal(err)
	}
	defer vf.Close()
	link := &discardableTestLink{testLink{rx: [][]byte{ethernetFrame()}}}
	vf.SetPacketLink(link)
	id := createTestEQ(t, vf)
	vf.eqs[id].mask[0] = 1 << 9
	for _, state := range []byte{0, 2} {
		in := make([]byte, 16)
		in[8], in[11], in[15] = 0x80, 1, state<<4
		if out := firmware(t, host, 0x751, in, 16); out[0] != 0 {
			t.Fatalf("VF policy: %x", out)
		}
	}
	if len(link.rx) != 0 {
		t.Fatal("coalesced link flap preserved stale packets")
	}
	if vf.eqs[id].producer != 0 {
		t.Fatal("PF callback performed VF event DMA")
	}
	if !vf.linkUp() {
		t.Fatal("link flap did not restore link")
	}
}

func TestDownLinkDrainsPacketsWithoutDMA(t *testing.T) {
	m, mem, link := packetFixture(t)
	m.port.vportAdmin = 0
	trace := &tracedMemory{Memory: mem}
	m.memory = trace
	for range 100 {
		link.rx = append(link.rx, ethernetFrame())
	}
	for range 3 {
		if err := m.HandleEvents(); err != nil {
			t.Fatal(err)
		}
	}
	if len(link.rx) != 0 || len(trace.reads) != 0 || m.cqs[2].producer != 0 {
		t.Fatalf("down link: pending=%d DMA reads=%v completions=%d", len(link.rx), trace.reads, m.cqs[2].producer)
	}
}
