//go:build !connectx9

// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/mpesw"
	"testing"
)

type pendingBackend struct {
	done, active  bool
	calls, resets int
}

func (b *pendingBackend) Ready() bool { return true }
func (b *pendingBackend) Activate(bool) byte {
	b.calls++
	if !b.done {
		return mpesw.Pending
	}
	b.active = true
	return 0
}
func (b *pendingBackend) Deactivate() byte { b.active = false; return 0 }
func (b *pendingBackend) Reset()           { b.active = false; b.resets++ }
func pendingFixture(t *testing.T) (*Model, *memory, *pendingBackend, []byte) {
	t.Helper()
	m, mem := newTestModel(t)
	m.ConfigureFunction(true, true, 0x020000041001, nil)
	m.ConfigureESwitchManager(true)
	b := &pendingBackend{}
	if err := m.ConfigureMultiportControl(b); err != nil {
		t.Fatal(err)
	}
	m.enabled, m.initialized = true, true
	d := request(mem, 0, mpesw.Create, 16)
	d[24], d[26] = 0x80, 2
	signDescriptor(d)
	writeBE(t, m, 0x18, 1)
	if m.pendingCommand == nil || d[63] != 1 {
		t.Fatal("command did not retain ownership")
	}
	return m, mem, b, d
}
func TestPendingLAGOwnershipAndCompletion(t *testing.T) {
	m, mem, b, d := pendingFixture(t)
	before := bytes.Clone(d)
	writes := len(mem.writes)
	writeBE(t, m, 0x18, 1)
	if len(mem.writes) != writes || !bytes.Equal(before, d) || b.calls != 1 {
		t.Fatal("duplicate doorbell restarted operation")
	}
	if err := m.HandleEvents(); err != nil {
		t.Fatal(err)
	}
	if d[63] != 1 || len(mem.writes) != writes {
		t.Fatal("pending command performed output DMA")
	}
	other := request(mem, 1, mpesw.Create, 16)
	other[24], other[26] = 0x80, 2
	signDescriptor(other)
	writeBE(t, m, 0x18, 2)
	if other[63] != 12 || b.calls != 2 {
		t.Fatal("second lifecycle command did not report busy")
	}
	b.done = true
	if err := m.HandleEvents(); err != nil {
		t.Fatal(err)
	}
	if d[63] != 0 || d[32] != 0 || xor(d) != 0xff || !b.active || m.pendingCommand != nil {
		t.Fatalf("completion: %x", d)
	}
	if got := mem.writes[len(mem.writes)-2:]; got[0] != 0x1020 || got[1] != 0x103f {
		t.Fatalf("ownership ordering: %x", got)
	}
}
func TestPendingLAGRevokesOnTimeoutResetAndSlotReuse(t *testing.T) {
	for _, kind := range []string{"timeout", "reset", "reuse", "queue", "read-failure", "write-failure"} {
		t.Run(kind, func(t *testing.T) {
			m, mem, b, d := pendingFixture(t)
			writes := len(mem.writes)
			switch kind {
			case "timeout":
				if err := m.pollPendingCommand(m.pendingCommand.deadline); err != nil {
					t.Fatal(err)
				}
				if d[63] != 0 || d[32] != 4 {
					t.Fatal("timeout did not complete with firmware error")
				}
			case "reset":
				m.Reset()
			case "reuse":
				d[60]++
				signDescriptor(d)
				before := bytes.Clone(d)
				if err := m.HandleEvents(); err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(before, d) {
					t.Fatal("abandoned descriptor overwritten")
				}
			case "queue":
				writeBE(t, m, 0x14, 0x2000)
			case "read-failure":
				mem.failRead = 0x1000
				if err := m.HandleEvents(); err == nil {
					t.Fatal("missing DMA error")
				}
			case "write-failure":
				b.done = true
				mem.failWrite = 0x1020
				if err := m.HandleEvents(); err == nil {
					t.Fatal("missing DMA error")
				}
			}
			if m.pendingCommand != nil || b.active || b.resets == 0 {
				t.Fatal("failed command retained operation/authority")
			}
			if kind != "timeout" && len(mem.writes) != writes {
				t.Fatal("revoked command wrote guest memory")
			}
		})
	}
}
func TestPendingLAGRejectsMailboxOutputBeforeStarting(t *testing.T) {
	m, mem, b, _ := pendingFixture(t)
	m.cancelPendingCommand()
	calls := b.calls
	d := request(mem, 0, mpesw.Create, 32)
	d[24], d[26] = 0x80, 2
	signDescriptor(d)
	writeBE(t, m, 0x18, 1)
	if m.pendingCommand != nil || b.calls != calls || d[63] != 0 || d[32] != 3 {
		t.Fatal("unsupported asynchronous mailbox started")
	}
}

func TestMultiportDriverDiscoveryRequiresCompleteWiring(t *testing.T) {
	for plane := uint8(0); plane < 2; plane++ {
		m, _ := newTestModel(t)
		m.ConfigurePlane(plane)
		m.ConfigureFunction(true, true, 0x020000041001, nil)
		m.ConfigureESwitchManager(true)
		if m.ConfigureMultiportDriver() == nil {
			t.Fatal("incomplete driver discovery enabled")
		}
		link := &modelMultiportLink{}
		if err := m.ConfigureMultiportForwarding(link); err != nil {
			t.Fatal(err)
		}
		if plane == 0 {
			if err := m.ConfigureMultiportControl(&pendingBackend{}); err != nil {
				t.Fatal(err)
			}
		}
		if err := m.ConfigureMultiportDriver(); err != nil {
			t.Fatal(err)
		}
		caps := m.maximumCaps()
		if get(caps[:], "cmd_hca_cap", "num_lag_ports") != 2 || get(caps[:], "cmd_hca_cap", "lag_master") != 1 {
			t.Fatal("LAG discovery")
		}
		if get(m.port.context[:], "nic_vport_context", "system_image_guid") != m.deviceGUID {
			t.Fatal("shared switch identity")
		}
		m.enabled = true
		out := firmware(t, m, 0x100, capabilityRequest(0x4b), 4112)
		if out[0] != 0 || get(out[16:], "port_selection_cap", "port_select_flow_table") != 1 {
			t.Fatal("port selection discovery")
		}
		out = firmware(t, m, 0x100, capabilityRequest(19), 4112)
		for _, name := range []string{"root_ft_on_other_esw", "esw_shared_ingress_acl", "merged_eswitch"} {
			if get(out[16:], "e_switch_cap", name) != 1 {
				t.Fatal(name)
			}
		}
	}
}

func capabilityRequest(modifier uint16) []byte {
	in := make([]byte, 16)
	binary.BigEndian.PutUint16(in[6:], modifier)
	return in
}

func TestPendingLAGCompletionSignalsExistingCommandEQOnce(t *testing.T) {
	m, mem, b, _ := pendingFixture(t)
	m.cancelPendingCommand()
	id := createTestEQ(t, m)
	writeBE(t, m, 0x2040, uint32(id)<<24)
	d := request(mem, 3, mpesw.Create, 16)
	d[24], d[26] = 0x80, 2
	signDescriptor(d)
	writeBE(t, m, 0x18, 1<<3)
	if m.eqs[id].producer != 0 || m.MSIXPending() != 0 || d[63] != 1 {
		t.Fatal("pending operation emitted completion")
	}
	b.done = true
	if err := m.HandleEvents(); err != nil {
		t.Fatal(err)
	}
	if d[63] != 0 || mem.data[0x20001] != 0x0a || binary.BigEndian.Uint32(mem.data[0x20020:]) != 1<<3 || m.MSIXPending() != 8 {
		t.Fatal("command completion EQ or slot bitmap missing")
	}
	if err := m.HandleEvents(); err != nil {
		t.Fatal(err)
	}
	if m.eqs[id].producer != 1 || m.MSIXPending() != 0 {
		t.Fatal("command completion repeated")
	}
}

func TestPendingLAGDoesNotCompleteIntoReusedEventQueue(t *testing.T) {
	m, mem, b, _ := pendingFixture(t)
	m.cancelPendingCommand()
	id := createTestEQ(t, m)
	d := request(mem, 3, mpesw.Create, 16)
	d[24], d[26] = 0x80, 2
	signDescriptor(d)
	writeBE(t, m, 0x18, 1<<3)
	original := m.eqs[id]
	replacement := *original
	replacement.Pages = []uint64{0x21000}
	m.eqs[id] = &replacement // Same ID after old queue destruction/recreation.
	b.done = true
	if err := m.HandleEvents(); err != nil {
		t.Fatal(err)
	}
	if d[63] != 0 || original.producer != 0 || replacement.producer != 0 || m.MSIXPending() != 0 {
		t.Fatal("deferred completion entered replacement EQ")
	}
}
