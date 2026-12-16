// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: MIT
package main

import (
	"bytes"
	"encoding/json"
	"github.com/NVIDIA/vmctl/devices/rshim/endpoint"
	"github.com/NVIDIA/vmctl/devices/rshim/frontend"
	"github.com/NVIDIA/vmctl/devices/rshim/model"
	"github.com/NVIDIA/vmctl/devices/rshim/tmfifo"
	"sync/atomic"
	"testing"
)

func TestCheckpointDoesNotCancelActiveInstallation(t *testing.T) {
	b := model.New("test")
	active := &atomic.Bool{}
	active.Store(true)
	stopped := false
	c := rshimCheckpoint{board: b, activeBoot: active, stop: func() { stopped = true }}
	if err := c.Freeze(t.Context()); err == nil {
		t.Fatal("froze active installer")
	}
	if stopped {
		t.Fatal("canceled active installer")
	}
}

func TestFrozenCheckpointOwnsStreamAndFrontendData(t *testing.T) {
	b := model.New("source")
	c := rshimCheckpoint{board: b, frontend: frontend.New(b), stream: &endpoint.StreamState{Pending: []uint64{1, 2}}, stop: func() {}}
	words, err := tmfifo.Encode(tmfifo.Frame{Type: tmfifo.Console, Payload: []byte("a partial console frame")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.stream.Decoder.Feed(words[0]); err != nil {
		t.Fatal(err)
	}
	if err := c.Freeze(t.Context()); err != nil {
		t.Fatal(err)
	}
	before, err := c.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	c.stream.Pending[0] = 99
	if _, err := c.stream.Decoder.Feed(words[1]); err != nil {
		t.Fatal(err)
	}
	c.board, c.frontend, c.stream = nil, nil, nil
	after, err := c.Serialize()
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("capture retained a live reference: %v", err)
	}
}

func TestInvalidDecoderDoesNotPublishFrontend(t *testing.T) {
	source := model.New("source")
	c := rshimCheckpoint{board: source, frontend: frontend.New(source), stream: &endpoint.StreamState{}, stop: func() {}}
	c.frontend.Write(model.DMAAddress, 0x12340000, 8)
	if err := c.Freeze(t.Context()); err != nil {
		t.Fatal(err)
	}
	saved := *c.captured
	saved.Stream.Decoder.Used = 8 // Offset without a frame must be rejected.
	data, err := json.Marshal(saved)
	if err != nil {
		t.Fatal(err)
	}
	target := model.New("target")
	front := frontend.New(target)
	restore := rshimCheckpoint{board: target, frontend: front, stream: &endpoint.StreamState{}}
	if err := restore.Deserialize(data); err == nil {
		t.Fatal("accepted corrupt decoder")
	}
	if got := front.Read(model.DMAAddress, 8); got != 0 {
		t.Fatalf("failed restore published source DMA address: %x", got)
	}
}
func TestCheckpointRetainsGuestDMAAndRuntimeBindings(t *testing.T) {
	b := model.New("test")
	f := frontend.New(b)
	f.Write(model.DMAAddress, 0x12340000, 8)
	c := rshimCheckpoint{board: b, frontend: f, stream: &endpoint.StreamState{Session: b.Session()}, stop: func() {}, start: func() error { return nil }}
	payload := []byte("partial console frame")
	words, err := tmfifo.Encode(tmfifo.Frame{Type: tmfifo.Console, Payload: payload})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.stream.Decoder.Feed(words[0]); err != nil {
		t.Fatal(err)
	}
	if err := c.Freeze(t.Context()); err != nil {
		t.Fatal(err)
	}
	data, err := c.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	dst := model.New("restored")
	front := frontend.New(dst)
	restored := rshimCheckpoint{board: dst, frontend: front, stream: &endpoint.StreamState{}}
	if err := restored.Deserialize(data); err != nil {
		t.Fatal(err)
	}
	if got := front.Read(model.DMAAddress, 8); got != 0x12340000 {
		t.Fatalf("DMA address = %x", got)
	}
	var frame *tmfifo.Frame
	for _, word := range words[1:] {
		frame, err = restored.stream.Decoder.Feed(word)
		if err != nil {
			t.Fatal(err)
		}
	}
	if frame == nil || !bytes.Equal(frame.Payload, payload) {
		t.Fatal("outer checkpoint dropped decoder state")
	}
	if !restored.stream.Reconnect {
		t.Fatal("restore did not request transport rebind")
	}
}
