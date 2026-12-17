// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package firmwareworker

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/model"
	"github.com/NVIDIA/vmctl/internal/devicefs"
	"github.com/NVIDIA/vmctl/pkg/device"
	state "github.com/NVIDIA/vmctl/pkg/device/firmware"
	"math/bits"
	"os"
	"sync/atomic"
	"testing"
	"time"
)

type checkpointVMD struct {
	device.VMD
	files device.FileSystem
}

func (v checkpointVMD) FS() (device.FileSystem, error) { return v.files, nil }

type checkpointMemory struct{}

func (checkpointMemory) Read(uint64, []byte) error  { return nil }
func (checkpointMemory) Write(uint64, []byte) error { return nil }

type checkpointNotify chan struct{}

func (n checkpointNotify) Notify() {
	select {
	case n <- struct{}{}:
	default:
	}
}

func TestCheckpointWorkerResumeDoesNotActivateBurnedFirmware(t *testing.T) {
	path := t.TempDir()
	if err := os.Chmod(path, 0700); err != nil {
		t.Fatal(err)
	}
	owner, err := devicefs.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := owner.Close(); err != nil {
			t.Error(err)
		}
	}()
	files, err := owner.FS()
	if err != nil {
		t.Fatal(err)
	}
	store := state.Store{FS: files.(device.LockedFileSystem), PSID: "MT_0000001774"}
	payload := []byte("checkpoint image")
	hash := sha256.Sum256(payload)
	digest := hex.EncodeToString(hash[:])
	manifest := state.Manifest{SHA256: digest, Size: int64(len(payload)), PSID: store.PSID, Version: "82.49.1887", Components: []state.Component{{Name: "nic", Version: "82.49.1887", SHA256: digest, Size: int64(len(payload))}}}
	if _, err := store.Stage(t.Context(), manifest, bytes.NewReader(payload)); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Activate(t.Context(), digest); err != nil {
		t.Fatal(err)
	}
	for _, resume := range []bool{true, false} {
		t.Run(map[bool]string{true: "resume", false: "cold attach"}[resume], func(t *testing.T) {
			m, err := model.NewConnectX9(checkpointMemory{})
			if err != nil {
				t.Fatal(err)
			}
			if err := m.SetFirmware("82.48.1886", store.PSID); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			var ready atomic.Bool
			notify := make(checkpointNotify, 1)
			done := make(chan error, 1)
			go func() {
				done <- Run(ctx, checkpointVMD{files: files}, m, store.PSID, make(chan struct{}), &ready, notify, Options{Resume: resume})
			}()
			select {
			case <-notify:
			case err := <-done:
				t.Fatalf("worker ended before readiness: %v", err)
			case <-time.After(2 * time.Second):
				t.Fatal("worker did not publish readiness")
			}
			cancel()
			if err := <-done; !errors.Is(err, context.Canceled) {
				t.Fatal(err)
			}
			expected := uint32(49)
			if resume {
				expected = 48
			}
			if got := bits.ReverseBytes32(uint32(m.Read(0, 4))) >> 16; got != expected {
				t.Fatalf("firmware minor=%d, expected %d", got, expected)
			}
			if !ready.Load() {
				t.Fatal("worker failed readiness")
			}
		})
	}
}
