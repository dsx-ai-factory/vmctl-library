// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/json"
	"fmt"
	"time"
)

type boardCheckpoint struct {
	Scratch                      [4]uint64
	BootMode, Semaphore, Session uint64
	HostToTile, TileToHost       []uint64
	LogWords                     [127]uint64
	LogIndex                     int
	Uptime                       time.Duration
}

// CheckpointReady excludes an installation or reset whose external lifecycle
// operation cannot be replayed. The caller must stop transport workers before
// Serialize; guest MMIO is gated by the native checkpoint owner.
func (b *Board) CheckpointReady() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.checkpointReady()
}
func (b *Board) checkpointReady() error {
	if b.reset != nil || b.bootMode != 1 || b.bootOrder.count != 0 || b.resetError != nil {
		return b.fail("freeze requires an idle, installed DPU", BootControl, ErrResetPending)
	}
	return nil
}
func fifoWords(q *wordFIFO) []uint64 {
	words := make([]uint64, q.count)
	for i := range words {
		words[i] = q.words[(q.head+i)%len(q.words)]
	}
	return words
}
func (b *Board) Serialize() (json.RawMessage, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.checkpointReady(); err != nil {
		return nil, err
	}
	return json.Marshal(boardCheckpoint{b.sp, b.bootMode, b.semaphore, b.session, fifoWords(&b.htt), fifoWords(&b.tth), b.logWords, b.logIndex, time.Since(b.started)})
}
func (b *Board) Deserialize(data json.RawMessage) error {
	var s boardCheckpoint
	if err := json.Unmarshal(data, &s); err != nil {
		return fmt.Errorf("decode RShim board: %w", err)
	}
	if s.Session == 0 || s.BootMode != 1 || s.Semaphore > 1 || s.LogIndex < 0 || s.LogIndex > len(s.LogWords) || s.Uptime < 0 || len(s.HostToTile) > TMWords || len(s.TileToHost) > TMWords {
		return b.fail("restore invalid board state", BootControl, ErrAccess)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.sp, b.bootMode, b.semaphore, b.session = s.Scratch, s.BootMode, s.Semaphore, s.Session
	b.logWords, b.logIndex, b.started = s.LogWords, s.LogIndex, time.Now().Add(-s.Uptime)
	b.boot.reset()
	b.bootOrder.reset()
	b.htt.reset()
	b.tth.reset()
	for _, word := range s.HostToTile {
		b.htt.push(word)
	}
	for _, word := range s.TileToHost {
		b.tth.push(word)
	}
	b.reset, b.resetError, b.resetTaken = nil, nil, false
	return nil
}
