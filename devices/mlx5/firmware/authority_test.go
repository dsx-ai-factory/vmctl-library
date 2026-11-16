// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package firmware

import (
	"bytes"
	"context"
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/control"
	"github.com/NVIDIA/vmctl/devices/mlx5/internal/testfs"
	"github.com/NVIDIA/vmctl/devices/mlx5/packet"
	"github.com/NVIDIA/vmctl/pkg/device"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type testPeer struct {
	id       device.PeerID
	roster   []device.PeerID
	network  map[device.PeerID]*testPeer
	incoming chan device.Message
	full     atomic.Bool
	offline  atomic.Bool
	mu       sync.Mutex
	watches  map[*testSubscription]bool
}

func (p *testPeer) List() []device.PeerInfo {
	var out []device.PeerInfo
	for _, id := range p.roster {
		if id != p.id {
			out = append(out, device.PeerInfo{ID: id, Port: string(id), Connected: !p.network[id].offline.Load()})
		}
	}
	return out
}
func (p *testPeer) TrySend(to device.PeerID, b []byte) device.SendResult {
	if p.full.Load() {
		return device.SendFull
	}
	other := p.network[to]
	if other == nil {
		return device.SendUnauthorized
	}
	select {
	case other.incoming <- device.Message{From: p.id, Data: bytes.Clone(b)}:
		other.notify()
		return device.SendQueued
	default:
		return device.SendFull
	}
}
func (p *testPeer) TryReceive() (device.Message, bool) {
	select {
	case m := <-p.incoming:
		return m, true
	default:
		return device.Message{}, false
	}
}
func testNetwork() map[device.PeerID]*testPeer {
	return testNetworkWithRoster("host", "dpu-b", "dpu")
}

// testNetworkWithRoster builds a network with an arbitrary peer set, so tests
// can exercise callers beyond the original fixed three-port membership.
func testNetworkWithRoster(roster ...device.PeerID) map[device.PeerID]*testPeer {
	n := map[device.PeerID]*testPeer{}
	for _, id := range roster {
		n[id] = &testPeer{id: id, roster: roster, network: n, incoming: make(chan device.Message, 128)}
	}
	return n
}
func until(t *testing.T, predicate func() bool) {
	t.Helper()
	// Durable initialization performs several fsyncs. Allow contention from
	// the recovery suite and race instrumentation on the same filesystem.
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		if predicate() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("device did not become ready")
}
func waitResponse(t *testing.T, p *testPeer) control.Response {
	t.Helper()
	var response control.Response
	until(t, func() bool {
		message, ok := p.TryReceive()
		if !ok {
			return false
		}
		var valid bool
		response, valid = control.DecodeResponse(message.Data)
		if !valid {
			t.Fatalf("bad response %x", message.Data)
		}
		return true
	})
	return response
}
func send(t *testing.T, p *testPeer, r control.Request) {
	t.Helper()
	b := r.Encode()
	if p.TrySend("dpu", b[:]) != device.SendQueued {
		t.Fatal("request not queued")
	}
}

func TestAuthorityOwnsStateWithoutGuestAndSurvivesReattachment(t *testing.T) {
	n := testNetwork()
	directory := testfs.New(t)
	a := startTestAuthority(t, directory, packet.NewRouter(n["dpu"]))
	t.Cleanup(func() {
		if err := a.Close(); err != nil {
			t.Error(err)
		}
	})
	until(t, func() bool { return a.current.Load() != nil })
	send(t, n["host"], control.Request{Operation: control.SetMode, ID: 1, Generation: 1, Mode: control.TrustedHost})
	if r := waitResponse(t, n["host"]); r.Status != control.Denied {
		t.Fatalf("host escalated: %+v", r)
	}
	n["dpu"].full.Store(true)
	send(t, n["dpu-b"], control.Request{Operation: control.SetMode, ID: 2, Generation: 1, Mode: control.TrustedHost})
	until(t, func() bool { return generation(a) == 2 })
	time.Sleep(20 * time.Millisecond)
	if generation(a) != 2 {
		t.Fatal("backpressure repeated mutation")
	}
	n["dpu"].full.Store(false)
	n["dpu"].notify()
	if r := waitResponse(t, n["dpu-b"]); r.Status != control.OK {
		t.Fatalf("DPU update: %+v", r)
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	// A fresh device process with no OS-local database restores the same state.
	a = startTestAuthority(t, directory, packet.NewRouter(n["dpu"]))
	until(t, func() bool { return a.current.Load() != nil })
	send(t, n["host"], control.Request{Operation: control.QueryMode, ID: 3})
	if r := waitResponse(t, n["host"]); r.Mode != control.TrustedHost || r.Generation != 2 {
		t.Fatalf("state lost: %+v", r)
	}
	if generation(a) != 2 || uint64(a.current.Load().Mode) != uint64(control.TrustedHost) {
		t.Fatal("OS snapshot differs")
	}
}

// TestAuthorityAnswersTheDPUsSecondPhysicalPort reproduces a bug found live:
// the second physical port ("dpu-b") is the same embedded management domain
// as "dpu-b", just a different PCI function on the same board, but the
// authority's caller-role lookup only recognized "host" and "dpu-b". A request
// from any other authenticated peer silently matched no role and was
// dropped without a reply, which on real hardware surfaced as mlxprivhost's
// "ICMD ICM not available" after its own request timed out — the peer
// connection itself was healthy throughout.
func TestAuthorityAnswersTheDPUsSecondPhysicalPort(t *testing.T) {
	n := testNetworkWithRoster("host", "dpu-b", "dpu-b", "dpu")
	a := startTestAuthority(t, testfs.New(t), packet.NewRouter(n["dpu"]))
	t.Cleanup(func() {
		if err := a.Close(); err != nil {
			t.Error(err)
		}
	})
	until(t, func() bool { return a.current.Load() != nil })
	send(t, n["dpu-b"], control.Request{Operation: control.SetMode, ID: 1, Generation: 1, Mode: control.TrustedHost})
	if r := waitResponse(t, n["dpu-b"]); r.Status != control.OK {
		t.Fatalf("dpu-b's request must be answered like dpu's: %+v", r)
	}
}

func TestAuthorityRejectsRepeatedStartAndLostState(t *testing.T) {
	n := testNetwork()
	directory := testfs.New(t)
	a := startTestAuthority(t, directory, packet.NewRouter(n["dpu"]))
	until(t, func() bool { return a.current.Load() != nil })
	if err := a.Start(directory, packet.NewRouter(n["dpu"])); err == nil {
		t.Fatal("authority started twice")
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	if err := directory.Remove(control.StateFile); err != nil {
		t.Fatal(err)
	}
	a = startTestAuthority(t, directory, packet.NewRouter(n["dpu"]))
	until(t, func() bool {
		select {
		case <-a.done:
			return true
		default:
			return false
		}
	})
	if err := a.Close(); err == nil {
		t.Fatal("lost state silently initialized")
	}
}

func TestConfigurationClientWaitsForAuthorityAndActivatesOnce(t *testing.T) {
	n := testNetwork()
	c := NewClient(packet.NewRouter(n["host"]).Configuration(), true)
	if _, ready := c.Poll(); ready {
		t.Fatal("invented configuration")
	}
	a := startTestAuthority(t, testfs.New(t), packet.NewRouter(n["dpu"]))
	defer func() {
		if err := a.Close(); err != nil {
			t.Error(err)
		}
	}()
	var config *control.Configuration
	until(t, func() bool { var ready bool; config, ready = c.Poll(); return ready })
	if config.Effective.Functions() != 2 || config.Mode != control.ZeroTrust {
		t.Fatalf("configuration: %+v", config)
	}
	generation := config.Generation
	c.Reset()
	until(t, func() bool { var ready bool; config, ready = c.Poll(); return ready })
	if config.Generation != generation {
		t.Fatal("unchanged reset changed generation")
	}
}

func TestImportedStateCannotFallBackAfterDatabaseLoss(t *testing.T) {
	directory := testfs.New(t)
	path := directory
	if err := control.Initialize(t.Context(), path, control.TrustedHost); err != nil {
		t.Fatal(err)
	}
	n := testNetwork()
	a := startTestAuthority(t, directory, packet.NewRouter(n["dpu"]))
	until(t, func() bool { return a.current.Load() != nil })
	if generation(a) != 1 || uint64(a.current.Load().Mode) != uint64(control.TrustedHost) {
		t.Fatal("imported mode replaced")
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	if err := path.Remove(control.StateFile); err != nil {
		t.Fatal(err)
	}
	a = startTestAuthority(t, directory, packet.NewRouter(n["dpu"]))
	until(t, func() bool {
		select {
		case <-a.done:
			return true
		default:
			return false
		}
	})
	if err := a.Close(); err == nil {
		t.Fatal("lost imported state was reinitialized")
	}
}

func startTestAuthority(t *testing.T, filesystem device.FileSystem, router *packet.Router) *Authority {
	t.Helper()
	authority := &Authority{}
	if err := authority.Start(filesystem, router); err != nil {
		t.Fatal(err)
	}
	return authority
}

type testSubscription struct {
	owner   *testPeer
	changed chan struct{}
}

func (s *testSubscription) Changes() <-chan struct{} { return s.changed }
func (s *testSubscription) Close() {
	s.owner.mu.Lock()
	defer s.owner.mu.Unlock()
	if s.owner.watches[s] {
		delete(s.owner.watches, s)
		close(s.changed)
	}
}
func (p *testPeer) Subscribe() device.PeerSubscription {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.watches == nil {
		p.watches = make(map[*testSubscription]bool)
	}
	s := &testSubscription{p, make(chan struct{}, 1)}
	p.watches[s] = true
	s.changed <- struct{}{}
	return s
}
func (p *testPeer) notify() {
	p.mu.Lock()
	defer p.mu.Unlock()
	for s := range p.watches {
		select {
		case s.changed <- struct{}{}:
		default:
		}
	}
}

func TestNativePrivilegeTracksCommittedModeWithoutReset(t *testing.T) {
	network := testNetwork()
	authority := startTestAuthority(t, testfs.New(t), packet.NewRouter(network["dpu"]))
	defer func() {
		if err := authority.Close(); err != nil {
			t.Error(err)
		}
	}()
	client := NewClient(packet.NewRouter(network["host"]).Configuration(), true)
	until(t, func() bool { _, ready := client.Poll(); return ready })
	if client.Trusted() {
		t.Fatal("factory mode granted native host privileges")
	}
	send(t, network["dpu-b"], control.Request{Operation: control.SetMode, ID: 10, Generation: 1, Mode: control.TrustedHost})
	if r := waitResponse(t, network["dpu-b"]); r.Status != control.OK {
		t.Fatalf("grant: %+v", r)
	}
	until(t, client.Trusted)
	old := *client.current
	send(t, network["dpu-b"], control.Request{Operation: control.SetMode, ID: 11, Generation: 2, Mode: control.ZeroTrust})
	if r := waitResponse(t, network["dpu-b"]); r.Status != control.OK {
		t.Fatalf("revoke: %+v", r)
	}
	until(t, func() bool { return !client.Trusted() })
	// Neither an old authority reply nor another attachment can restore trust.
	stale := client.request
	stale.reply = true
	stale.config = old
	network["host"].incoming <- device.Message{From: "dpu", Data: stale.encode()}
	stale.config.Generation = 4
	network["host"].incoming <- device.Message{From: "dpu-b", Data: stale.encode()}
	if client.Trusted() {
		t.Fatal("stale or unauthenticated update restored privilege")
	}
	send(t, network["dpu-b"], control.Request{Operation: control.SetMode, ID: 12, Generation: 3, Mode: control.TrustedHost})
	if r := waitResponse(t, network["dpu-b"]); r.Status != control.OK {
		t.Fatalf("grant: %+v", r)
	}
	until(t, client.Trusted)
	network["dpu"].offline.Store(true)
	if client.Trusted() {
		t.Fatal("disconnected authority retained native host privilege")
	}
	network["dpu"].offline.Store(false)
	until(t, client.Trusted)
}

func generation(a *Authority) uint64 {
	if c := a.current.Load(); c != nil {
		return c.Generation
	}
	return 0
}

// A local PCI function's ACCESS_REG reaches the same management registers as
// the ICMD gateway, executed by the authority worker that owns the store.
func TestAuthorityAccessExecutesManagementRegisters(t *testing.T) {
	n := testNetwork()
	a := startTestAuthority(t, testfs.New(t), packet.NewRouter(n["dpu"]))
	defer a.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	mgir := make([]byte, 160)
	status, err := a.Access(ctx, control.DPU, 0x9020, false, mgir)
	if err != nil || status != 0 {
		t.Fatalf("MGIR: status %d, err %v", status, err)
	}
	if !bytes.Equal(mgir[48:62], []byte("VMCTL_SOFTWARE")) {
		t.Fatalf("MGIR PSID: %q", mgir[48:64])
	}
	mnvgc := make([]byte, 16)
	if status, err := a.Access(ctx, control.DPU, 0x9034, true, mnvgc); err != nil || status != 6 {
		t.Fatalf("MNVGC SET: status %d, err %v; want method not supported", status, err)
	}
	if status, err := a.Access(ctx, control.DPU, 0x1234, false, make([]byte, 16)); err != nil || status != 4 {
		t.Fatalf("unknown register: status %d, err %v", status, err)
	}
}

func TestAuthorityAccessFailsAfterClose(t *testing.T) {
	n := testNetwork()
	a := startTestAuthority(t, testfs.New(t), packet.NewRouter(n["dpu"]))
	until(t, func() bool { return a.current.Load() != nil })
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if _, err := a.Access(ctx, control.DPU, 0x9020, false, make([]byte, 160)); err == nil {
		t.Fatal("access after close succeeded")
	}
}

// A saved PF_TOTAL_SF change is pending on the register path, CURRENT
// differing from NEXT and MFRL reporting pci_rescan_required, until the device
// authority starts again: its start is the firmware start that applies the
// saved configuration.
func TestAuthorityStartAppliesSavedNVConfig(t *testing.T) {
	n := testNetwork()
	directory := testfs.New(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	a := startTestAuthority(t, directory, packet.NewRouter(n["dpu"]))
	t.Cleanup(func() {
		if err := a.Close(); err != nil {
			t.Error(err)
		}
	})
	factory := mnvda(ctx, t, a, mnvdaNext, nil)
	sfs := bytes.Clone(factory)
	binary.BigEndian.PutUint32(sfs, binary.BigEndian.Uint32(sfs)&^0xffff|30) // PF_TOTAL_SF=30
	mnvda(ctx, t, a, mnvdaNext, sfs)
	pending := func(a *Authority, current []byte, rescan bool) {
		t.Helper()
		if got := mnvda(ctx, t, a, mnvdaNext, nil); !bytes.Equal(got, sfs) {
			t.Fatalf("NEXT %x, want %x", got, sfs)
		}
		if got := mnvda(ctx, t, a, mnvdaCurrent, nil); !bytes.Equal(got, current) {
			t.Fatalf("CURRENT %x, want %x", got, current)
		}
		mfrl := make([]byte, 8)
		if status, err := a.Access(ctx, control.DPU, 0x9028, false, mfrl); err != nil || status != 0 {
			t.Fatalf("MFRL: status %d, err %v", status, err)
		}
		if got := binary.BigEndian.Uint32(mfrl[4:])>>31 == 1; got != rescan {
			t.Fatalf("MFRL %x: pci_rescan_required %v, want %v", mfrl, got, rescan)
		}
	}
	pending(a, factory, true)

	// The firmware restarts with the saved configuration.
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	a = startTestAuthority(t, directory, packet.NewRouter(n["dpu"]))
	pending(a, sfs, false)
}

// MNVDA access modes (header bits 23..22).
const (
	mnvdaNext    = 0
	mnvdaCurrent = 1
)

// mnvda reads PF1's PCI TLV in the given access mode through the authority's
// register path, or writes it when value is not nil, and returns the TLV data.
func mnvda(ctx context.Context, t *testing.T, a *Authority, mode uint32, value []byte) []byte {
	t.Helper()
	data := make([]byte, 12+16)
	binary.BigEndian.PutUint32(data, 0x03000200|mode<<22|16)
	binary.BigEndian.PutUint32(data[4:], control.NVPFPCI|1<<10)
	copy(data[12:], value)
	if status, err := a.Access(ctx, control.DPU, 0x9024, value != nil, data); err != nil || status != 0 {
		t.Fatalf("MNVDA mode %d write=%v: status %d, err %v", mode, value != nil, status, err)
	}
	return data[12:]
}

func TestCheckpointAuthorityReopensStoreWithoutReset(t *testing.T) {
	n := testNetwork()
	a := startTestAuthority(t, testfs.New(t), packet.NewRouter(n["dpu"]))
	defer func() {
		if err := a.Close(); err != nil {
			t.Error(err)
		}
	}()
	until(t, func() bool { return a.current.Load() != nil })
	before := *a.current.Load()
	if err := a.Freeze(t.Context()); err != nil {
		t.Fatal(err)
	}
	if a.cancel != nil {
		t.Fatal("worker still running")
	}
	if err := a.Resume(t.Context()); err != nil {
		t.Fatal(err)
	}
	send(t, n["host"], control.Request{Operation: control.QueryMode, ID: 55})
	response := waitResponse(t, n["host"])
	if response.Generation != before.Generation || response.Mode != before.Mode {
		t.Fatalf("configuration changed: %+v", response)
	}
}
