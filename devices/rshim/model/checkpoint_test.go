// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/json"
	"testing"
)

func TestCheckpointRetainsRegistersAndFIFOOrder(t *testing.T) {
	b := New("source")
	for offset, value := range map[uint64]uint64{Scratchpad1: 123, Scratchpad2: 456, HostToTileData: 789} {
		if err := b.Write(offset, value, 8); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := b.SendDPU(b.Session(), []uint64{11, 22, 33}); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Read(TileToHostData, 8); err != nil {
		t.Fatal(err)
	}
	if err := b.AppendLog(b.Session(), "installed"); err != nil {
		t.Fatal(err)
	}
	data, err := b.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	restored := New("destination")
	if err := restored.Deserialize(data); err != nil {
		t.Fatal(err)
	}
	for offset, want := range map[uint64]uint64{Scratchpad1: 123, Scratchpad2: 456, HostToTileStatus: 1, TileToHostStatus: 2} {
		got, err := restored.Read(offset, 8)
		if err != nil || got != want {
			t.Fatalf("%x: got %d want %d: %v", offset, got, want, err)
		}
	}
	for _, want := range []uint64{22, 33} {
		got, err := restored.Read(TileToHostData, 8)
		if err != nil || got != want {
			t.Fatalf("FIFO %d != %d: %v", got, want, err)
		}
	}
	var s boardCheckpoint
	if err := json.Unmarshal(data, &s); err != nil {
		t.Fatal(err)
	}
	s.LogIndex = 128
	bad, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	if err := restored.Deserialize(bad); err == nil {
		t.Fatal("accepted invalid log index")
	}
	if got, err := restored.Read(Scratchpad1, 8); err != nil || got != 123 {
		t.Fatal("invalid restore mutated board", err)
	}
}
func TestCheckpointRejectsInstallation(t *testing.T) {
	b := New("source")
	if err := b.Write(BootControl, 0, 8); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Serialize(); err == nil {
		t.Fatal("accepted active boot mode")
	}
}
