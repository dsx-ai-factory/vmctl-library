// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package eswitch

import (
	"bytes"
	"encoding/json"
	"log"
	"strings"
	"testing"
	"time"

	"github.com/nvidia-dev/vmctl/devices/mlx5/ib/management"
	"github.com/nvidia-dev/vmctl/devices/mlx5/ib/transport"
)

func ibFaultFrame(t *testing.T, opcode byte, psn uint32) []byte {
	t.Helper()
	p := transport.Packet{Opcode: opcode, SourceQPN: 3, DestinationQPN: 4, SourceGeneration: 2, DestinationGeneration: 3, SourceLID: 1, DestinationLID: 2, PKey: 0xffff, QKey: 0x11111111, PSN: psn, Payload: []byte("payload stays private")}
	if opcode == transport.OpACK || opcode == transport.OpReadRequest {
		p.Payload = nil
	}
	wire, err := marshalInfiniBandSession(p)
	if err != nil {
		t.Fatal(err)
	}
	return wire
}

func ibFaultFixture(t *testing.T, mode, target string, count, skip uint32) (*Engine, *ibTestCable, *infiniBandFaults) {
	t.Helper()
	m, _ := ibFirmwareFixture(t, 0x111)
	f, err := newInfiniBandFaults(InfiniBandFaultConfig{mode, target, count, skip, ""}, "b")
	if err != nil {
		t.Fatal(err)
	}
	m.ib.faults = f
	m.ib.sessions.peer[3] = 2
	m.ib.sessions.local[4] = 3
	l := &ibTestCable{up: true}
	m.ib.link = l
	return m, l, f
}

func TestInfiniBandFaultConfigBounds(t *testing.T) {
	for _, c := range []InfiniBandFaultConfig{{Mode: "off", Count: 1}, {Mode: "drop", Target: "rc-request", Count: 0}, {Mode: "drop", Target: "rc-request", Count: 1025}, {Mode: "drop", Target: "rc-request", Count: 1, Skip: 1<<20 + 1}, {Mode: "random", Target: "ud", Count: 1}, {Mode: "drop", Target: "management", Count: 1}} {
		if _, err := newInfiniBandFaults(c, "a"); err == nil {
			t.Fatalf("accepted invalid config %+v", c)
		}
	}
	f, err := newInfiniBandFaults(InfiniBandFaultConfig{}, "a")
	if err != nil || f != nil {
		t.Fatalf("disabled defaults: %v %v", f, err)
	}
	if _, err := newInfiniBandFaults(InfiniBandFaultConfig{"drop", "ud", 1024, 1 << 20, ""}, "a"); err != nil {
		t.Fatal(err)
	}
	m, _ := ibFirmwareFixture(t, 0x222)
	if err := m.ConfigureInfiniBandFaults(InfiniBandFaultConfig{"drop", "ud", 1, 0, ""}); err == nil {
		t.Fatal("allowed reconfiguration of running HCA")
	}
}

func TestInfiniBandFaultSelectionBudgetAndManagementBypass(t *testing.T) {
	m, l, f := ibFaultFixture(t, "drop", "rc-request", 2, 1)
	data := ibFaultFrame(t, transport.OpSendOnly, 7)
	sessions := newInfiniBandSessions()
	control := sessions.snapshot()
	management := bytes.Clone(data)
	management[15] = 0
	other := ibFaultFrame(t, transport.OpACK, 7)
	l.rx = [][]byte{control, management, other, data, data, data, data}
	for i, want := range [][]byte{control, management, other, data, nil, nil, data} {
		got, ok := m.nextInfiniBandInput()
		if !ok || !bytes.Equal(got, want) {
			t.Fatalf("input%d got%v want%v", i, got, want)
		}
	}
	stats := m.InfiniBandFaultStats()
	if stats.Applied != 2 || stats.Scheduled != 2 || stats.Remaining != 0 || stats.Eligible != 4 || stats.Skipped != 1 || stats.Held || stats.Pending {
		t.Fatalf("stats %+v", stats)
	}
	if m.ibCounters.rxErrors.packets != 2 {
		t.Fatal("injected drops missing receive-error counters")
	}
	if !f.bound || f.scope.source != 3 || f.scope.destination != 4 {
		t.Fatal("first data QP was not bound")
	}
}

func TestInfiniBandFaultDuplicateAndMalformedOwnTheirBytes(t *testing.T) {
	for _, mode := range []string{"duplicate", "malformed"} {
		t.Run(mode, func(t *testing.T) {
			m, l, _ := ibFaultFixture(t, mode, "ud", 1, 0)
			original := ibFaultFrame(t, transport.OpUDSendOnly, 5)
			before := bytes.Clone(original)
			l.rx = [][]byte{original}
			got, ok := m.nextInfiniBandInput()
			if !ok {
				t.Fatal("missing packet")
			}
			if mode == "duplicate" {
				got[ibSessionHeader+8] = 0xff
				duplicate, ok := m.nextInfiniBandInput()
				if !ok || !bytes.Equal(duplicate, before) {
					t.Fatal("duplicate aliases first delivery")
				}
			} else {
				if _, err := transport.Parse(got[ibSessionHeader:]); err == nil {
					t.Fatal("malformed injection was accepted by normal parser")
				}
				if !bytes.Equal(original, before) {
					t.Fatal("malformed injection mutated owned source evidence")
				}
			}
			if m.InfiniBandFaultStats().Applied != 1 {
				t.Fatal("missing applied evidence")
			}
		})
	}
}

func TestInfiniBandFaultReorderEvidenceAndTimeout(t *testing.T) {
	for _, second := range []string{"next", "same", "none"} {
		t.Run(second, func(t *testing.T) {
			m, l, f := ibFaultFixture(t, "reorder", "rc-response", 1, 0)
			now := time.Unix(1, 0)
			f.now = func() time.Time { return now }
			first := ibFaultFrame(t, transport.OpReadResponseFirst, 8)
			next := ibFaultFrame(t, transport.OpReadResponseLast, 9)
			l.rx = [][]byte{first}
			if got, ok := m.nextInfiniBandInput(); !ok || got != nil {
				t.Fatal("first packet was not held")
			}
			// A management frame remains deliverable while a data packet is held.
			sessions := newInfiniBandSessions()
			control := sessions.snapshot()
			l.rx = append(l.rx, control)
			if got, ok := m.nextInfiniBandInput(); !ok || !bytes.Equal(got, control) {
				t.Fatal("reorder blocked management progress")
			}
			if second != "none" {
				selected := next
				if second == "same" {
					selected = first
				}
				l.rx = append(l.rx, selected)
				if got, ok := m.nextInfiniBandInput(); !ok || !bytes.Equal(got, selected) {
					t.Fatal("second packet was not delivered first")
				}
			}
			if second != "next" {
				if f.stats.Applied != 0 {
					t.Fatal("same PSN or timeout falsely claimed reorder coverage")
				}
				now = now.Add(infiniBandReorderHold)
			}
			if got, ok := m.nextInfiniBandInput(); !ok || !bytes.Equal(got, first) {
				t.Fatal("held packet was lost")
			}
			want := uint32(0)
			if second == "next" {
				want = 1
			}
			if stats := m.InfiniBandFaultStats(); stats.Applied != want || stats.Held || stats.Pending || stats.Remaining != 0 {
				t.Fatalf("stats %+v", stats)
			}
		})
	}
}

func TestInfiniBandFaultScopeAndResetDoNotRearm(t *testing.T) {
	m, l, f := ibFaultFixture(t, "reorder", "rc-request", 8, 0)
	original := ibFaultFrame(t, transport.OpSendOnly, 3)
	l.rx = [][]byte{original}
	if got, ok := m.nextInfiniBandInput(); !ok || got != nil {
		t.Fatal("missing hold")
	}
	different := bytes.Clone(original)
	different[27]++ // Same QPN, new source lifetime.
	l.rx = append(l.rx, different)
	if got, ok := m.nextInfiniBandInput(); !ok || !bytes.Equal(got, different) {
		t.Fatal("fault crossed QP lifetime")
	}
	m.Reset()
	if stats := m.InfiniBandFaultStats(); !stats.Retired || stats.Held || stats.Pending || stats.Scheduled != 1 || stats.Remaining != 7 {
		t.Fatalf("reset rearmed/leaked fault state: %+v", stats)
	}
	if got, _ := f.apply(original); !bytes.Equal(got, original) || f.stats.Scheduled != 1 {
		t.Fatal("reset rebound an old QP identity")
	}
}

func TestInfiniBandFaultJSONEvidenceIsMachineReadable(t *testing.T) {
	var output bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&output)
	defer log.SetOutput(previous)
	m, l, _ := ibFaultFixture(t, "drop", "rc-request", 1, 0)
	l.rx = [][]byte{ibFaultFrame(t, transport.OpSendOnly, 42)}
	m.nextInfiniBandInput()
	line := strings.TrimSpace(output.String())
	_, encoded, ok := strings.Cut(line, "mlx5-ib-fault ")
	if !ok {
		t.Fatalf("missing stable evidence prefix: %s", line)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(encoded), &got); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]any{"version": float64(1), "attachment": "b", "mode": "drop", "target": "rc-request", "action": "drop", "applied": true, "eligible_packets": float64(1), "skipped_packets": float64(0), "faults_scheduled": float64(1), "faults_applied": float64(1), "remaining": float64(0), "source_qpn": float64(3), "destination_qpn": float64(4), "source_generation": float64(2), "destination_generation": float64(3), "psn": float64(42)} {
		if got[key] != want {
			t.Fatalf("evidence %s=%v want%v", key, got[key], want)
		}
	}
	if strings.Contains(line, "payload stays private") {
		t.Fatal("evidence contains payload")
	}
}

// Pump genuine encoded session packets through the production receive fault
// hook and normal parser/engine. Explicit clock steps make retry tests bounded
// and independent of host scheduler timing; no production sleep/timer is used.
func ibFaultPump(t *testing.T, a, b *Engine, now time.Time) []error {
	t.Helper()
	var rejections []error
	for pass := 0; pass < 128; pass++ {
		for _, m := range []*Engine{a, b} {
			if err := m.ib.engine.Tick(now); err != nil {
				t.Fatal(err)
			}
		}
		progress := false
		for _, pair := range [][2]*Engine{{a, b}, {b, a}} {
			from, to := pair[0], pair[1]
			if p, ok := from.ib.engine.NextRemotePacket(); ok {
				data, err := marshalInfiniBandSession(p)
				if err != nil {
					t.Fatal(err)
				}
				to.ib.link.(*ibTestCable).rx = append(to.ib.link.(*ibTestCable).rx, data)
				progress = true
			}
			for n := 0; n < 3; n++ {
				data, ok := to.nextInfiniBandInput()
				if !ok {
					break
				}
				progress = true
				if data == nil {
					continue
				}
				p, deliver, err := to.receiveInfiniBandSession(data)
				if err != nil {
					rejections = append(rejections, err)
					continue
				}
				if deliver {
					if err := to.ib.engine.Receive(p); err != nil {
						t.Fatal(err)
					}
				}
			}
		}
		if !progress {
			break
		}
	}
	return rejections
}

func ibFaultFastQP(t *testing.T, m *Engine, qpn uint32) {
	t.Helper()
	c, err := m.ib.engine.QP(qpn)
	if err != nil {
		t.Fatal(err)
	}
	c.Timeout = time.Millisecond
	c.Retry = 2
	if err := m.ib.engine.ModifyQP(c); err != nil {
		t.Fatal(err)
	}
	m.ib.qps[qpn].config = c
}

func ibFaultPayload(length int) []byte {
	payload := make([]byte, length)
	for i := range payload {
		// Distinguish offsets and MTU-sized blocks so a duplicated or misplaced
		// segment cannot satisfy the full-buffer integrity comparison.
		payload[i] = byte(i) ^ byte(i>>8) ^ byte((i>>12)*37)
	}
	return payload
}

func TestInfiniBandInjectedRCFaultsRetryAndPreserveIntegrity(t *testing.T) {
	for _, mode := range []string{"drop", "duplicate", "malformed"} {
		t.Run(mode, func(t *testing.T) {
			a, _, b, bm, aq, _ := ibPair(t, 0)
			ibPump(t, a, b)
			ibFaultFastQP(t, a, aq)
			f, err := newInfiniBandFaults(InfiniBandFaultConfig{mode, "rc-request", 1, 0, ""}, "b")
			if err != nil {
				t.Fatal(err)
			}
			b.ib.faults = f
			payload := ibFaultPayload(5000)
			want := bytes.Clone(bm.data)
			copy(want[0x70000:], payload)
			ibSessionPost(t, a, aq, transport.SendRequest{WorkID: 7, Operation: transport.Write, Inline: payload, RemoteAddress: 0x70000, RemoteKey: 0x144, Signaled: true})
			now := time.Now()
			var rejected []error
			for round := 0; round < 5; round++ {
				rejected = append(rejected, ibFaultPump(t, a, b, now.Add(time.Duration(round)*10*time.Millisecond))...)
			}
			c, ok := a.ib.engine.NextCompletion()
			if !ok || c.Status != transport.Success || c.WorkID != 7 {
				t.Fatalf("RC failed to recover: %+v", c)
			}
			if !bytes.Equal(bm.data, want) {
				t.Fatal("fault changed RDMA data")
			}
			if f.stats.Applied != 1 {
				t.Fatal("test did not apply selected fault")
			}
			writes := 0
			for _, address := range bm.writes {
				if address >= 0x70000 && address < 0x70000+uint64(len(payload)) {
					writes++
				}
			}
			if writes != 2 {
				t.Fatalf("duplicate/retry performed %d DMA writes, want two segments", writes)
			}
			if mode == "malformed" {
				if len(rejected) != 1 || !strings.Contains(rejected[0].Error(), "invalid InfiniBand packet header") {
					t.Fatalf("malformed rejection=%v", rejected)
				}
			} else if len(rejected) != 0 {
				t.Fatalf("unexpected parse rejection %v", rejected)
			}
		})
	}
}

func TestInfiniBandInjectedACKLossSuppressesDuplicateDelivery(t *testing.T) {
	a, _, b, bm, aq, bq := ibPair(t, 0)
	ibPump(t, a, b)
	ibFaultFastQP(t, a, aq)
	f, err := newInfiniBandFaults(InfiniBandFaultConfig{"drop", "rc-response", 1, 0, ""}, "a")
	if err != nil {
		t.Fatal(err)
	}
	a.ib.faults = f
	if err := b.ib.engine.PostReceive(bq, transport.ReceiveRequest{WorkID: 9, SGEs: []transport.SGE{{Address: 0x70000, Length: 32, Key: 0x144}}}); err != nil {
		t.Fatal(err)
	}
	ibSessionPost(t, a, aq, transport.SendRequest{WorkID: 7, Operation: transport.Send, Inline: []byte("one delivery"), Signaled: true})
	now := time.Now()
	for round := 0; round < 5; round++ {
		if rejected := ibFaultPump(t, a, b, now.Add(time.Duration(round)*10*time.Millisecond)); len(rejected) != 0 {
			t.Fatal(rejected)
		}
	}
	c, ok := a.ib.engine.NextCompletion()
	if !ok || c.Status != transport.Success {
		t.Fatalf("sender completion %+v", c)
	}
	c, ok = b.ib.engine.NextCompletion()
	if !ok || c.Status != transport.Success || c.WorkID != 9 {
		t.Fatalf("receive completion %+v", c)
	}
	if _, ok := b.ib.engine.NextCompletion(); ok {
		t.Fatal("ACK loss caused duplicate delivery")
	}
	if string(bm.data[0x70000:0x7000c]) != "one delivery" || f.stats.Applied != 1 {
		t.Fatal("missing payload/fault")
	}
}

func TestInfiniBandInjectedRetryExhaustionLeavesMemoryUnchanged(t *testing.T) {
	a, _, b, bm, aq, _ := ibPair(t, 0)
	ibPump(t, a, b)
	ibFaultFastQP(t, a, aq)
	f, err := newInfiniBandFaults(InfiniBandFaultConfig{"drop", "rc-request", 32, 0, ""}, "b")
	if err != nil {
		t.Fatal(err)
	}
	b.ib.faults = f
	before := bytes.Clone(bm.data)
	ibSessionPost(t, a, aq, transport.SendRequest{WorkID: 7, Operation: transport.Write, Inline: []byte("must not arrive"), RemoteAddress: 0x70000, RemoteKey: 0x144, Signaled: true})
	now := time.Now()
	for round := 0; round < 5; round++ {
		if rejected := ibFaultPump(t, a, b, now.Add(time.Duration(round)*10*time.Millisecond)); len(rejected) != 0 {
			t.Fatal(rejected)
		}
	}
	c, ok := a.ib.engine.NextCompletion()
	if !ok || c.Status != transport.RetryExceeded {
		t.Fatalf("expected retry exhaustion: %+v", c)
	}
	if !bytes.Equal(bm.data, before) || f.stats.Applied != 3 {
		t.Fatalf("retry exhaustion mutated memory or wrong retries: %+v", f.stats)
	}
	// Unused fault budget stays attached to the failed lifetime. A fresh
	// connection must be usable without disabling the qualification profile.
	otherA, otherB := ibCreateQP(t, a, 0, false), ibCreateQP(t, b, 0, false)
	ibReadyQP(t, a, otherA, otherB, 2)
	ibReadyQP(t, b, otherB, otherA, 1)
	if _, _, err := a.receiveInfiniBandSession(b.ib.sessions.snapshot()); err != nil {
		t.Fatal(err)
	}
	if _, _, err := b.receiveInfiniBandSession(a.ib.sessions.snapshot()); err != nil {
		t.Fatal(err)
	}
	ibSessionPost(t, a, otherA, transport.SendRequest{WorkID: 8, Operation: transport.Write, Inline: []byte("fresh"), RemoteAddress: 0x71000, RemoteKey: 0x144, Signaled: true})
	if rejected := ibFaultPump(t, a, b, now.Add(60*time.Millisecond)); len(rejected) != 0 {
		t.Fatal(rejected)
	}
	c, ok = a.ib.engine.NextCompletion()
	if !ok || c.Status != transport.Success || c.WorkID != 8 || string(bm.data[0x71000:0x71005]) != "fresh" || f.stats.Applied != 3 {
		t.Fatalf("fresh-QP recovery failed: %+v", c)
	}
}

func TestInfiniBandInjectedReadResponseReorderRecovers(t *testing.T) {
	a, am, b, bm, aq, _ := ibPair(t, 0)
	ibPump(t, a, b)
	ibFaultFastQP(t, a, aq)
	f, err := newInfiniBandFaults(InfiniBandFaultConfig{"reorder", "rc-response", 1, 0, ""}, "a")
	if err != nil {
		t.Fatal(err)
	}
	a.ib.faults = f
	payload := ibFaultPayload(9000)
	copy(bm.data[0x70000:], payload)
	want := bytes.Clone(am.data)
	copy(want[0x60000:], payload)
	before := bytes.Clone(bm.data)
	ibSessionPost(t, a, aq, transport.SendRequest{WorkID: 7, Operation: transport.Read, SGEs: []transport.SGE{{Address: 0x60000, Length: uint32(len(payload)), Key: 0x144}}, RemoteAddress: 0x70000, RemoteKey: 0x144, Signaled: true})
	now := time.Now()
	f.now = func() time.Time { return now }
	for round := 0; round < 5; round++ {
		now = now.Add(10 * time.Millisecond)
		if rejected := ibFaultPump(t, a, b, now); len(rejected) != 0 {
			t.Fatal(rejected)
		}
	}
	c, ok := a.ib.engine.NextCompletion()
	if !ok || c.Status != transport.Success {
		t.Fatalf("READ failed after reorder: %+v", c)
	}
	if f.stats.Applied != 1 || f.held != nil || f.ready != nil || !bytes.Equal(am.data, want) || !bytes.Equal(bm.data, before) {
		t.Fatal("READ did not recover from actual packet reordering")
	}
}

func TestInfiniBandInjectedUDLossDoesNotInventReceipt(t *testing.T) {
	a, _, b, bm, aq, bq := ibPair(t, 2)
	ibPump(t, a, b)
	f, err := newInfiniBandFaults(InfiniBandFaultConfig{"drop", "ud", 1, 0, ""}, "b")
	if err != nil {
		t.Fatal(err)
	}
	b.ib.faults = f
	if err := b.ib.engine.PostReceive(bq, transport.ReceiveRequest{WorkID: 8, SGEs: []transport.SGE{{Address: 0x70000, Length: 64, Key: 0x144}}}); err != nil {
		t.Fatal(err)
	}
	before := bytes.Clone(bm.data)
	ibSessionPost(t, a, aq, transport.SendRequest{WorkID: 1, Operation: transport.Send, DestinationQPN: bq, DestinationLID: 2, QKey: 0x11111111, Inline: []byte("drop me"), Signaled: true})
	now := time.Now()
	if rejected := ibFaultPump(t, a, b, now); len(rejected) != 0 {
		t.Fatal(rejected)
	}
	if c, ok := a.ib.engine.NextCompletion(); !ok || c.Status != transport.Success {
		t.Fatalf("UD local completion %+v", c)
	}
	if _, ok := b.ib.engine.NextCompletion(); ok || !bytes.Equal(before, bm.data) {
		t.Fatal("lost UD datagram reported receipt or wrote memory")
	}
	ibSessionPost(t, a, aq, transport.SendRequest{WorkID: 2, Operation: transport.Send, DestinationQPN: bq, DestinationLID: 2, QKey: 0x11111111, Inline: []byte("arrived")})
	if rejected := ibFaultPump(t, a, b, now); len(rejected) != 0 {
		t.Fatal(rejected)
	}
	if c, ok := b.ib.engine.NextCompletion(); !ok || c.WorkID != 8 || string(bm.data[0x70000:0x70007]) != "arrived" {
		t.Fatalf("UD receive did not remain posted %+v", c)
	}
}

func TestInfiniBandFaultPortSelectionValidatesBothAttachments(t *testing.T) {
	for _, port := range []string{"a", "b"} {
		t.Run(port, func(t *testing.T) {
			m, err := NewInfiniBand(&memory{data: make([]byte, 1<<20)}, management.Config{NodeGUID: 1, PortGUID: 2, DeviceID: 0x1017})
			if err != nil {
				t.Fatal(err)
			}
			m.CaptureAttachment = port
			config := InfiniBandFaultConfig{Mode: "drop", Target: "ud", Count: 1, Port: "b"}
			if err := m.ConfigureInfiniBandFaults(config); err != nil {
				t.Fatal(err)
			}
			if (m.ib.faults != nil) != (port == "b") {
				t.Fatal("fault activated on wrong attachment")
			}
			config.Count = 1025
			if err := m.ConfigureInfiniBandFaults(config); err == nil {
				t.Fatal("unselected attachment skipped configuration validation")
			}
		})
	}
}

func TestInfiniBandReadReorderBypassesACKAndSinglePacketReads(t *testing.T) {
	m, l, _ := ibFaultFixture(t, "reorder", "rc-read-response", 1, 0)
	ack := ibFaultFrame(t, transport.OpACK, 1)
	only := ibFaultFrame(t, transport.OpReadResponseOnly, 2)
	first := ibFaultFrame(t, transport.OpReadResponseFirst, 3)
	last := ibFaultFrame(t, transport.OpReadResponseLast, 4)
	l.rx = [][]byte{ack, only, first, last}
	for i, want := range [][]byte{ack, only, nil, last, first} {
		got, ok := m.nextInfiniBandInput()
		if !ok || !bytes.Equal(got, want) {
			t.Fatalf("packet%d did not follow selected reorder semantics", i)
		}
	}
	if stats := m.InfiniBandFaultStats(); stats.Eligible != 2 || stats.Applied != 1 || stats.Scheduled != 1 {
		t.Fatalf("single-packet reads/ACKs spent reorder budget: %+v", stats)
	}
}

func TestInfiniBandFaultsDoNotConsumeBudgetOnStaleSessions(t *testing.T) {
	m, l, _ := ibFaultFixture(t, "drop", "rc-request", 1, 0)
	old := ibFaultFrame(t, transport.OpSendOnly, 1)
	old[27]++
	current := ibFaultFrame(t, transport.OpSendOnly, 2)
	l.rx = [][]byte{old, current}
	if got, ok := m.nextInfiniBandInput(); !ok || !bytes.Equal(got, old) {
		t.Fatal("stale packet consumed injection budget")
	}
	if got, ok := m.nextInfiniBandInput(); !ok || got != nil {
		t.Fatal("current packet did not receive fault")
	}
	if stats := m.InfiniBandFaultStats(); stats.Eligible != 1 || stats.Applied != 1 {
		t.Fatalf("stale-session stats %+v", stats)
	}
}

func TestInfiniBandFaultsPreserveSMAAndUnrelatedQPProgress(t *testing.T) {
	a, am, b, bm, aq, _ := ibPair(t, 0)
	for _, m := range []*Engine{a, b} {
		q := ibCreateQP(t, m, 7, false)
		lid := uint16(1)
		if m == a {
			lid = 2
		}
		ibReadyQP(t, m, q, 0, lid)
	}
	ibPump(t, a, b)
	f, err := newInfiniBandFaults(InfiniBandFaultConfig{Mode: "drop", Target: "rc-request", Count: 32}, "b")
	if err != nil {
		t.Fatal(err)
	}
	b.ib.faults = f
	ibSessionPost(t, a, aq, transport.SendRequest{Operation: transport.Write, Inline: []byte("blocked"), RemoteAddress: 0x70000, RemoteKey: 0x144})
	if err := a.ib.engine.PostReceive(0, transport.ReceiveRequest{WorkID: 9, SGEs: []transport.SGE{{Address: 0x72000, Length: 256, Key: 0x144}}}); err != nil {
		t.Fatal(err)
	}
	request := ibManagementRequest()
	ibSessionPost(t, a, 0, transport.SendRequest{Operation: transport.Send, Inline: request.Payload, DestinationQPN: 0, DestinationLID: 0xffff})
	ibPump(t, a, b)
	if am.data[0x72003] != 0x81 || a.cqs[2].producer != 1 {
		t.Fatal("data fault prevented SMA response")
	}
	if !allZero(bm.data[0x70000:0x70007]) || f.stats.Applied != 1 {
		t.Fatal("data fault was not exercised")
	}
	otherA, otherB := ibCreateQP(t, a, 0, false), ibCreateQP(t, b, 0, false)
	ibReadyQP(t, a, otherA, otherB, 2)
	ibReadyQP(t, b, otherB, otherA, 1)
	ibPump(t, a, b)
	ibSessionPost(t, a, otherA, transport.SendRequest{Operation: transport.Write, Inline: []byte("healthy"), RemoteAddress: 0x73000, RemoteKey: 0x144, Signaled: true})
	ibPump(t, a, b)
	if string(bm.data[0x73000:0x73007]) != "healthy" || f.stats.Applied != 1 {
		t.Fatal("fault crossed into another QP")
	}
}
