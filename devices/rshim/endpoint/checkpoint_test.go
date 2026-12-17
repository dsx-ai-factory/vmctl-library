// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package endpoint

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/NVIDIA/vmctl/devices/rshim/model"
	"github.com/NVIDIA/vmctl/devices/rshim/tmfifo"
	"github.com/NVIDIA/vmctl/pkg/device"
	"net"
	"testing"
	"time"
)

func TestCheckpointContinuesPartialFrames(t *testing.T) {
	b := model.New("source")
	frame := tmfifo.Frame{Type: tmfifo.Console, Payload: bytes.Repeat([]byte("x"), 4096)}
	words, err := tmfifo.Encode(frame)
	if err != nil {
		t.Fatal(err)
	}
	state := StreamState{Session: b.Session()}
	for _, word := range words[:4] {
		if _, err := state.Decoder.Feed(word); err != nil {
			t.Fatal(err)
		}
	}
	n, err := b.SendDPU(b.Session(), words)
	if !errors.Is(err, model.ErrFull) {
		t.Fatalf("expected backpressure, got %v", err)
	}
	state.Pending = words[n:]
	boardData, err := b.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	streamData, err := json.Marshal(&state)
	if err != nil {
		t.Fatal(err)
	}
	restored := model.New("destination")
	if err := restored.Deserialize(boardData); err != nil {
		t.Fatal(err)
	}
	var stream StreamState
	if err := json.Unmarshal(streamData, &stream); err != nil {
		t.Fatal(err)
	}
	var result *tmfifo.Frame
	for _, word := range words[4:] {
		result, err = stream.Decoder.Feed(word)
		if err != nil {
			t.Fatal(err)
		}
	}
	if result == nil || !bytes.Equal(result.Payload, frame.Payload) {
		t.Fatal("partial receive frame lost")
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		done <- (Transport{Board: restored, State: &stream}).sendHost(ctx, restored.Session(), make(chan tmfifo.Frame), newConsoleBuffer())
	}()
	got := readFrame(t, restored)
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if !bytes.Equal(got.Payload, frame.Payload) {
		t.Fatal("partial send frame lost")
	}
}
func TestCheckpointReconnectDoesNotResetBoard(t *testing.T) {
	b := model.New("restored")
	session := b.Session()
	chip := &controlledChip{state: device.ChipState{Power: "on", Generation: "new-runtime"}, peers: make(chan net.Conn, 2)}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	state := &StreamState{Session: session, Reconnect: true}
	go func() { done <- (Transport{Board: b, State: state}).Control(ctx, chip) }()
	peer := waitConsole(t, chip)
	if b.Session() != session {
		t.Error("restore fabricated a DPU reset")
	}
	chip.mu.Lock()
	chip.state.Generation = "actual-reset"
	chip.mu.Unlock()
	second := waitConsole(t, chip)
	if b.Session() == session {
		t.Error("real reset failed to invalidate old stream")
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Error(err)
		}
	case <-time.After(3 * time.Second):
		t.Error("worker failed to stop")
	}
	if err := peer.Close(); err != nil {
		t.Error(err)
	}
	if err := second.Close(); err != nil {
		t.Error(err)
	}
}
