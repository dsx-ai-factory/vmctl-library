// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package checkpoint

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/NVIDIA/vmctl/devices/mlx5/shared/checkpointjson"
)

func TestCheckpointEncodingPreservesSmallLegacyState(t *testing.T) {
	c := fixture(t)
	raw, err := c.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	var header struct{ Version int }
	if err := json.Unmarshal(raw, &header); err != nil {
		t.Fatal(err)
	}
	if header.Version != 1 {
		t.Fatalf("small snapshot changed format: %d", header.Version)
	}
	target := fixture(t)
	if err := target.Deserialize(raw); err != nil {
		t.Fatal(err)
	}
}

func TestCheckpointEncodingRoundTripBeyondNativeLimit(t *testing.T) {
	raw := append([]byte(`{"Version":1,"data":"`), bytes.Repeat([]byte("0123456789abcdef"), (65<<20)/16)...)
	raw = append(raw, []byte(`"}`)...)
	wire, err := encodeState(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(wire) >= wireLimit {
		t.Fatalf("compressed payload has %d bytes", len(wire))
	}
	decoded, err := decodeState(wire)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(decoded, raw) {
		t.Fatal("large state bytes changed")
	}
}

func TestCheckpointCompressedInputRejectsCorruptionAndBounds(t *testing.T) {
	raw := append([]byte(`{"Version":1,"data":"`), bytes.Repeat([]byte("a"), compressionThreshold)...)
	raw = append(raw, []byte(`"}`)...)
	wire, err := encodeState(raw)
	if err != nil {
		t.Fatal(err)
	}
	var original compressedState
	if err := json.Unmarshal(wire, &original); err != nil {
		t.Fatal(err)
	}
	cases := map[string]func(*compressedState){
		"codec":               func(s *compressedState) { s.Encoding = "other" },
		"negative-size":       func(s *compressedState) { s.Size = -1 },
		"zero-size":           func(s *compressedState) { s.Size = 0 },
		"over-expanded-bound": func(s *compressedState) { s.Size = checkpointjson.ExpandedLimit + 1 },
		"declared-too-short":  func(s *compressedState) { s.Size-- },
		"declared-too-long":   func(s *compressedState) { s.Size++ },
		"invalid-header":      func(s *compressedState) { s.Data[0] ^= 0xff },
		"invalid-checksum":    func(s *compressedState) { s.Data[len(s.Data)-5] ^= 0xff },
		"truncated":           func(s *compressedState) { s.Data = s.Data[:len(s.Data)-1] },
		"trailing-bytes":      func(s *compressedState) { s.Data = append(s.Data, 0) },
		"concatenated-stream": func(s *compressedState) { s.Data = append(s.Data, original.Data...) },
		"unsupported-version": func(s *compressedState) { s.Version = 3 },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			s := original
			s.Data = bytes.Clone(s.Data)
			change(&s)
			damaged, err := json.Marshal(s)
			if err != nil {
				t.Fatal(err)
			}
			target := fixture(t)
			if err := target.Deserialize(damaged); err == nil {
				t.Fatal("accepted invalid compressed checkpoint")
			}
			if target.Restored() || target.Model.RunningFirmwareLoaded() {
				t.Fatal("invalid envelope published model state")
			}
		})
	}
}
