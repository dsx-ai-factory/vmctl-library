// SPDX-License-Identifier: MIT
// Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
package main

import (
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"sync/atomic"
	"time"

	"github.com/NVIDIA/vmctl/pkg/device"
	"github.com/NVIDIA/vmctl/pkg/device/native"
)

// At bus 9 address 0x52 a four-byte read returns format, current, staged and
// readiness. Each value uses bit 0 for host privilege and bit 1 for CPU mode.
// A two-byte write (format, desired bits) stages both settings atomically.
// Readback acknowledges persistence; repeated writes are idempotent.
type settingsPort struct {
	view     atomic.Uint32
	buf      [38]byte
	erase    atomic.Pointer[string]
	requests chan string
	pos      int
	reading  bool
	writes   chan byte
}

func (p *settingsPort) Start(read bool) bool {
	p.pos = 0
	p.reading = read
	if read {
		v := p.view.Load()
		p.buf = [38]byte{1, byte(v), byte(v >> 8), byte(v >> 16), 0xe1}
		if value := p.erase.Load(); value != nil {
			p.buf[5] = byte(len(*value))
			copy(p.buf[6:], *value)
		}
	}
	return true
}
func (p *settingsPort) Read() byte {
	if p.pos >= len(p.buf) {
		return 0xff
	}
	b := p.buf[p.pos]
	p.pos++
	return b
}
func (p *settingsPort) Write(b byte) bool {
	if p.pos < 0 || p.pos >= len(p.buf) || (p.pos == 0 && b != 1 && b != 2) ||
		(p.pos > 0 && p.buf[0] == 1 && (p.pos != 1 || b > 3)) ||
		(p.pos > 0 && p.buf[0] == 2 && (p.pos == 1 && b > 32 || p.pos >= 2 && p.pos >= 2+int(p.buf[1]))) {
		p.pos = -1
		return false
	}
	p.buf[p.pos] = b
	p.pos++
	return true
}
func (p *settingsPort) NACK() {}
func (p *settingsPort) Stop() {
	if !p.reading && p.buf[0] == 2 && p.pos >= 2 && p.pos == 2+int(p.buf[1]) {
		select {
		case p.requests <- string(p.buf[2:p.pos]):
		default:
		}
	}
	if !p.reading && p.buf[0] == 1 && p.pos == 2 {
		select {
		case p.writes <- p.buf[1]:
		default:
		}
	}
	p.pos = 0
}

type settingsState struct {
	Current, Staged byte
	Boot            [16]byte
	Erase           string
}

func (s settingsState) encode() []byte {
	return append(append([]byte{1, s.Current, s.Staged}, s.Boot[:]...), s.Erase...)
}
func loadSettings(store fs.FS) (settingsState, error) {
	var s settingsState
	data, err := fs.ReadFile(store, "bios-state")
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	if (len(data) < 19 || len(data) > 51) || data[0] != 1 || data[1] > 3 || data[2] > 3 {
		return s, fmt.Errorf("invalid saved BIOS settings")
	}
	s.Current, s.Staged = data[1], data[2]
	copy(s.Boot[:], data[3:19])
	s.Erase = string(data[19:])
	return s, nil
}
func saveSettings(store device.FileSystem, s settingsState) error {
	f, err := store.OpenFile("bios-state.tmp", os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(s.encode())
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err := store.Rename("bios-state.tmp", "bios-state"); err != nil {
		return err
	}
	return store.Sync(".")
}
func (p *settingsPort) worker(store device.FileSystem, peers device.ObservablePeers, s settingsState, stop <-chan struct{}) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	publish := func() {
		value := s.Erase
		p.erase.Store(&value)
		p.view.Store(uint32(s.Current) | uint32(s.Staged)<<8 | 1<<16)
	}
	publish()
	commit := func(next settingsState) {
		if s == next {
			return
		}
		if err := saveSettings(store, next); err != nil {
			log.Printf("BIOS settings save: %v", err)
			return
		}
		s = next
		publish()
	}
	sub := peers.Subscribe()
	defer sub.Close()
	refresh := func() {
		var boot device.PeerID
		for _, peer := range peers.List() {
			if peer.Port == "boot" && peer.Connected {
				if boot != "" {
					return
				}
				boot = peer.ID
			}
		}
		for {
			m, ok := peers.TryReceive()
			if !ok {
				return
			}
			if boot != "" && m.From == boot && len(m.Data) == 16 {
				next := s
				next.observeBoot([16]byte(m.Data))
				commit(next)
			}
		}
	}
	for {
		select {
		case <-stop:
			return
		case value := <-p.requests:
			next := s
			next.Erase = value
			commit(next)
		case value := <-p.writes:
			refresh()
			next := s
			next.Staged = value
			commit(next)
		case _, ok := <-sub.Changes():
			if !ok {
				return
			}
			refresh()
		case <-tick.C:
			for _, peer := range peers.List() {
				if peer.Port != "boot" || !peer.Connected {
					continue
				}
				peers.TrySend(peer.ID, []byte{0x42})
			}
		}
	}
}

// Repeated boot announcements are snapshots. Only a new identity applies
// settings. The first snapshot establishes the baseline on attach.
func (s *settingsState) observeBoot(id [16]byte) {
	if id != s.Boot {
		if s.Boot != ([16]byte{}) {
			s.Current = s.Staged
		}
		s.Boot = id
	}
}
func setupSettings(s *native.Setup) error {
	p := &settingsPort{writes: make(chan byte, 1), requests: make(chan string, 1)}
	if err := s.UseFilesystem(); err != nil {
		return err
	}
	if err := s.I2CTarget(9, 0x52, p); err != nil {
		return err
	}
	stop := make(chan struct{})
	var done chan struct{}
	if err := s.OnAttach(func() error {
		store, err := s.VMD().FS()
		if err != nil {
			return err
		}
		state, err := loadSettings(store)
		if err != nil {
			return err
		}
		peers, ok := s.Peers().(device.ObservablePeers)
		if !ok {
			return fmt.Errorf("BIOS boot identity notifications unavailable")
		}
		done = make(chan struct{})
		go func() { defer close(done); p.worker(store, peers, state, stop) }()
		return nil
	}); err != nil {
		return err
	}
	if err := s.OnClose(func() error {
		if done != nil {
			close(stop)
			<-done
		}
		return nil
	}); err != nil {
		return err
	}
	return s.Attach()
}
