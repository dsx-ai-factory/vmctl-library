// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package virsh

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/NVIDIA/vmctl/pkg/device/firmware"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestFirmwareCommandParsing(t *testing.T) {
	for _, args := range [][]string{
		{"firmware-state", PowerTargetDomain},
		{"firmware-stage", PowerTargetDomain, "manifest.json", "payload.bin"},
		{"firmware-activate", PowerTargetDomain, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},
	} {
		if _, err := parseCommand(args); err != nil {
			t.Errorf("%v: %v", args, err)
		}
	}
	for _, args := range [][]string{
		{"firmware-state", "other"}, {"firmware-state", PowerTargetDomain, "extra"},
		{"firmware-stage", PowerTargetDomain, "manifest.json"},
		{"firmware-activate", PowerTargetDomain, "invalid"},
	} {
		if _, err := parseCommand(args); err == nil {
			t.Errorf("accepted %v", args)
		}
	}
}

func TestFirmwareStateWireResponse(t *testing.T) {
	clientConn, serverConn := net.Pipe()
	completed := make(chan error, 1)
	go func() {
		var result error
		defer func() { completed <- errors.Join(result, serverConn.Close()) }()
		var request mediaRequest
		if result = json.NewDecoder(serverConn).Decode(&request); result != nil {
			return
		}
		if request.Operation != "firmware-state" || request.Manifest != nil || request.SizeBytes != 0 {
			result = fmt.Errorf("unexpected request: %+v", request)
			return
		}
		result = json.NewEncoder(serverConn).Encode(mediaResponse{Version: 1, Firmware: &firmware.Snapshot{Schema: 1, PSID: "MT_0000001774", Phase: "idle"}})
	}()
	output, err := (Client{Dialer: pipeDialer{connection: clientConn}, Deadline: time.Second}).Run(t.Context(), []string{"firmware-state", PowerTargetDomain})
	if err != nil {
		t.Fatal(err)
	}
	var state firmware.Snapshot
	if err := json.Unmarshal([]byte(output), &state); err != nil {
		t.Fatal(err)
	}
	if state.Phase != "idle" || state.PSID != "MT_0000001774" {
		t.Fatalf("state=%+v", state)
	}
	if err := <-completed; err != nil {
		t.Fatal(err)
	}
}

func TestFirmwareManifestRejectsUnknownAndOversizeData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "manifest.json")
	for _, data := range []string{`{"unknown":true}`, strings.Repeat("x", 16385), `{} {}`} {
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := readFirmwareManifest(path); err == nil {
			t.Fatal("invalid manifest accepted")
		}
	}
}
