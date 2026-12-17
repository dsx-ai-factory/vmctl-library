// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestLegacyGeneralCapabilitiesEnvelope(t *testing.T) {
	m, _ := newTestModel(t)
	m.enabled = true
	for _, modifier := range []uint16{0, 1} {
		in := make([]byte, 16)
		binary.BigEndian.PutUint16(in, 0x100)
		binary.BigEndian.PutUint16(in[6:], modifier)
		full, legacy := make([]byte, 4112), make([]byte, 272)
		if err := m.dispatch(in, full); err != nil || full[0] != 0 {
			t.Fatalf("full query: %v status=%x", err, full[0])
		}
		if err := m.dispatch(in, legacy); err != nil || legacy[0] != 0 {
			t.Fatalf("legacy query: %v status=%x", err, legacy[0])
		}
		if !bytes.Equal(legacy, full[:272]) {
			t.Fatal("legacy query differs from the general capability prefix")
		}
	}
	for _, tc := range []struct{ modifier, size uint16 }{{0, 271}, {1, 273}, {2, 272}, {14, 272}} {
		in, out := make([]byte, 16), make([]byte, tc.size)
		binary.BigEndian.PutUint16(in, 0x100)
		binary.BigEndian.PutUint16(in[6:], tc.modifier)
		if err := m.dispatch(in, out); err != nil || out[0] != 0x51 {
			t.Fatalf("invalid envelope %+v: %v status=%x", tc, err, out[0])
		}
	}
}

func TestLegacySetGeneralCapabilitiesEnvelope(t *testing.T) {
	m, _ := newTestModel(t)
	m.enabled = true
	in, out := make([]byte, 272), make([]byte, 16)
	binary.BigEndian.PutUint16(in, 0x109)
	copy(in[16:], m.caps[:])
	if err := m.dispatch(in, out); err != nil || out[0] != 0 {
		t.Fatalf("legacy set: %v status=%x", err, out[0])
	}
	before := m.caps
	in[16] ^= 0x80
	clear(out)
	if err := m.dispatch(in, out); err != nil || out[0] == 0 || m.caps != before {
		t.Fatalf("legacy envelope bypassed capability validation: %v status=%x", err, out[0])
	}
}

func TestLegacyInitializeHCA(t *testing.T) {
	for _, tc := range []struct {
		name    string
		enabled bool
		issi    uint16
		size    int
		dirty   bool
		success bool
	}{
		{"legacy", true, 0, 16, false, true},
		{"disabled", false, 0, 16, false, false},
		{"legacy-reserved", true, 0, 16, true, false},
		{"truncated", true, 0, 15, false, false},
		{"partial-modern", true, 0, 24, false, false},
		{"modern-without-negotiation", true, 0, 32, false, false},
		{"modern", true, 1, 32, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, _ := newTestModel(t)
			m.enabled = tc.enabled
			m.issi = tc.issi
			in, out := make([]byte, tc.size), make([]byte, 16)
			binary.BigEndian.PutUint16(in, 0x102)
			if tc.dirty {
				in[11] = 1
			}
			if err := m.dispatch(in, out); err != nil {
				t.Fatal(err)
			}
			if (out[0] == 0) != tc.success || m.initialized != tc.success {
				t.Fatalf("status=%x initialized=%v", out[0], m.initialized)
			}
			if tc.success {
				clear(out)
				_ = m.dispatch(in, out)
				if out[0] == 0 {
					t.Fatal("duplicate initialization accepted")
				}
			}
		})
	}
}
