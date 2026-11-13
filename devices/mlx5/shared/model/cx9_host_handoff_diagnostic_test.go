//go:build connectx9

// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0
package model

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// This is a boundary experiment, not a full snapshot/driver replay. The baseline
// is a recorded plane-2 failure. The counterfactual explicitly moves its packet
// and match state after decapsulation into a plane-0 HWS host-output rule.
// It intentionally defines no production trigger for that handoff.
func TestCX9CapturedHostHandoffDiagnostic(t *testing.T) {
	raw, err := os.ReadFile("testdata/cx9_host_handoff_trace.json")
	if err != nil {
		t.Fatal(err)
	}
	var capture struct {
		Plane int
		Trace struct {
			Events []struct {
				Stage  string
				Table  uint32
				Detail string
				Header string `json:"header_hex"`
				Match  string `json:"match_hex"`
			}
		}
	}
	if err := json.Unmarshal(raw, &capture); err != nil {
		t.Fatal(err)
	}
	var frame []byte
	var match [512]byte
	var jump, fallback bool
	for _, e := range capture.Trace.Events {
		if e.Stage == "selected" && e.Table == 211 && frame == nil {
			frame, err = hex.DecodeString(e.Header)
			if err != nil {
				t.Fatal(err)
			}
			b, err := hex.DecodeString(e.Match)
			if err != nil || len(b) != len(match) {
				t.Fatal("invalid captured match")
			}
			copy(match[:], b)
		}
		jump = jump || e.Stage == "selected" && strings.Contains(e.Detail, "kind=1 destination=90 ")
		fallback = fallback || e.Stage == "dispatch" && strings.Contains(e.Detail, "kind=2 destination=74 ")
	}
	if capture.Plane != 2 || len(frame) != 63 || !jump || !fallback {
		t.Fatal("fixture does not describe the recorded post-decap failure")
	}
	if binary.BigEndian.Uint16(frame[12:14]) != 0x0800 || binary.BigEndian.Uint16(frame[36:38]) != 49000 {
		t.Fatal("unexpected tenant packet")
	}
	m, mem, wire, sq, rtc, _ := gtaFixture(t)
	host := &testLink{}
	m.SetManagedLinks(host, wire)
	m.remoteAdmin = 2
	m.setHostGate(true)
	stc := binary.BigEndian.Uint32(m.hwsLeaves[resourceKey{hwsRTC, rtc}].context[32:36])
	// Explicit local host output on receiving function 0. No cross-function
	// resolution or driver request is implied by this injected action.
	mustCommand(t, m, 0xa01, stcModify(0, stc, 1, 0x85, 3, 0))
	postGTA(t, m, mem, sq, gtaWQE(sq, rtc, 0, false, frame))
	if mem.data[0x4003f] != 0 {
		t.Fatal("GTA installation failed")
	}
	// Resolve the programmed action directly: a transfer into the destination
	// function's terminal action must not reclassify original wire ingress as
	// fresh host ingress. Full cross-function table traversal is not modeled here.
	var hit *flowEntry
	for _, entry := range m.hwsLeaves[resourceKey{hwsRTC, rtc}].entries {
		hit = &entry.flow
	}
	if hit == nil || hit.kind != 0 || hit.destination != 0 {
		t.Fatalf("host action not installed: %+v", hit)
	}
	packet := &flowPacket{frame: bytes.Clone(frame)}
	next := match
	m.deliverManagedFlow(hit, next, packet, 0)
	if len(host.tx) != 1 || !bytes.Equal(host.tx[0], frame) {
		t.Fatalf("host delivery: packets=%d", len(host.tx))
	}
	if match != next {
		t.Fatal("terminal delivery changed match metadata")
	}
	if len(wire.tx) != 0 {
		t.Fatal("host packet escaped onto external wire")
	}
	t.Log("Recorded baseline: post-decap jump 90 -> software TIR 74; explicit function-0 HWS host output: one byte-identical tenant packet, no wire output")
}
