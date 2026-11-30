// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package virsh

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestManagedMediaNativeBMCContract(t *testing.T) {
	payload := []byte("installer ISO bytes\x00\xff")
	digest := sha256.Sum256(payload)
	path := filepath.Join(t.TempDir(), "installer.iso")
	if err := os.WriteFile(path, payload, 0600); err != nil {
		t.Fatal(err)
	}
	for _, op := range []string{"state", "import", "insert", "eject", "destroy"} {
		for _, bad := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/bad=%v", op, bad), func(t *testing.T) {
				client, server := net.Pipe()
				if err := server.SetDeadline(time.Now().Add(time.Second)); err != nil {
					t.Fatal(err)
				}
				done := make(chan error, 1)
				device := mediaDevice{ID: "media-id", SHA256: hex.EncodeToString(digest[:]), SizeBytes: int64(len(payload)), Inserted: op == "insert"}
				go func() {
					var result error
					defer func() { done <- errors.Join(result, server.Close()) }()
					reader := bufio.NewReader(server)
					var line []byte
					line, result = reader.ReadBytes('\n')
					if result != nil {
						return
					}
					var req mediaRequest
					result = json.Unmarshal(line, &req)
					if result != nil {
						return
					}
					want := op
					if op == "state" {
						want = "list"
					}
					if op == "import" {
						want = "create"
					}
					if req.Operation != want || req.Version != 1 {
						result = fmt.Errorf("unexpected request %+v", req)
						return
					}
					if op == "import" {
						body := make([]byte, len(payload))
						_, result = io.ReadFull(reader, body)
						if result != nil {
							return
						}
						if !bytes.Equal(body, payload) || req.SHA256 != device.SHA256 || req.SizeBytes != device.SizeBytes || req.MediaID != "" {
							result = fmt.Errorf("upload mismatch")
							return
						}
					} else if op != "state" && req.MediaID != device.ID {
						result = fmt.Errorf("wrong ID %q", req.MediaID)
						return
					}
					response := mediaResponse{Version: 1, Device: &device}
					if op == "state" {
						list := []mediaDevice{device}
						response.Media = &list
						response.Device = nil
					}
					if bad {
						if op == "state" {
							response.Media = nil
						} else {
							wrong := device
							wrong.ID = "wrong"
							wrong.SHA256 = "wrong"
							response.Device = &wrong
						}
					}
					result = json.NewEncoder(server).Encode(response)
				}()
				args := []string{"media-" + op, PowerTargetDomain}
				if op == "import" {
					args = append(args, path)
				} else if op != "state" {
					args = append(args, "media-id")
				}
				output, err := (Client{Dialer: pipeDialer{connection: client}, Deadline: time.Second}).Run(t.Context(), args)
				if serverErr := <-done; serverErr != nil {
					t.Fatal(serverErr)
				}
				if bad {
					if err == nil {
						t.Fatalf("accepted invalid acknowledgement: %s", output)
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				var want any = device
				if op == "state" {
					want = []mediaDevice{device}
				}
				encoded, err := json.Marshal(want)
				if err != nil {
					t.Fatal(err)
				}
				if output != string(encoded)+"\n" {
					t.Fatalf("output %q, want %s", output, encoded)
				}
			})
		}
	}
}

func TestManagedMediaRejectsInvalidInputs(t *testing.T) {
	for _, args := range [][]string{{"media-state", "other"}, {"media-state", PowerTargetDomain, "extra"}, {"media-import", PowerTargetDomain}, {"media-insert", PowerTargetDomain, ""}, {"media-unknown", PowerTargetDomain, "id"}} {
		if _, err := parseCommand(args); err == nil {
			t.Fatalf("accepted %v", args)
		}
	}
	empty := filepath.Join(t.TempDir(), "empty")
	if err := os.WriteFile(empty, nil, 0600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{empty, t.TempDir(), empty + "missing"} {
		if _, err := (Client{}).Run(t.Context(), []string{"media-import", PowerTargetDomain, path}); err == nil {
			t.Fatalf("accepted %s", path)
		}
	}
}
