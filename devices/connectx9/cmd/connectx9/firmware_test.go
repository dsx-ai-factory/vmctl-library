// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"github.com/nvidia-dev/vmctl/devices/connectx9/model"
	"github.com/nvidia-dev/vmctl/internal/devicefs"
	"github.com/nvidia-dev/vmctl/pkg/device"
	"github.com/nvidia-dev/vmctl/pkg/device/firmware"
	"math/bits"
	"os"
	"sync/atomic"
	"testing"
	"time"
)

type firmwareVMD struct {
	device.VMD
	files device.FileSystem
}

func (v firmwareVMD) FS() (device.FileSystem, error) { return v.files, nil }

type firmwareNotifier chan struct{}

func (n firmwareNotifier) Notify() {
	select {
	case n <- struct{}{}:
	default:
	}
}
func TestFirmwareWorkerLatchesOnlyActiveImageOnReset(t *testing.T) {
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
	store := firmware.Store{FS: files.(device.LockedFileSystem), PSID: "MT_0000001774"}
	var ready atomic.Bool
	m := &model.Model{}
	refresh := make(chan struct{}, 1)
	notify := make(firmwareNotifier, 1)
	cancel, done := startFirmware(firmwareVMD{files: files}, m, store.PSID, refresh, &ready, notify)
	defer func() { cancel(); <-done }()
	wait := func() {
		t.Helper()
		select {
		case <-notify:
		case <-time.After(2 * time.Second):
			t.Fatal("firmware readiness not published")
		}
		if !ready.Load() {
			t.Fatal("readiness false")
		}
	}
	wait()
	rev := func() uint32 { return bits.ReverseBytes32(uint32(m.Read(0, 4))) }
	if rev() != 0 {
		t.Fatal("initial version is not zero")
	}
	data := []byte("modeled NIC payload")
	hash := sha256.Sum256(data)
	digest := hex.EncodeToString(hash[:])
	manifest := firmware.Manifest{SHA256: digest, Size: int64(len(data)), PSID: store.PSID, Version: "test", Components: []firmware.Component{{Name: "nic", Version: "82.48.1886", Size: int64(len(data)), SHA256: digest}}}
	if _, err := store.Stage(t.Context(), manifest, bytes.NewReader(data)); err != nil {
		t.Fatal(err)
	}
	m.BeginFirmwareReset()
	if !ready.Load() {
		t.Fatal("warm reset withdrew PCI readiness")
	}
	refresh <- struct{}{}
	wait()
	if rev() != 0 {
		t.Fatal("staged metadata changed running version")
	}
	if _, err := store.Activate(t.Context(), digest); err != nil {
		t.Fatal(err)
	}
	if rev() != 0 {
		t.Fatal("activation changed already-latched running version")
	}
	m.BeginFirmwareReset()
	if !ready.Load() {
		t.Fatal("warm reset withdrew PCI readiness")
	}
	refresh <- struct{}{}
	wait()
	if rev()&0xffff != 82 || rev()>>16 != 48 {
		t.Fatalf("new active version not latched: %#x", rev())
	}
	ctx, cancelNow := context.WithCancel(t.Context())
	cancelNow()
	if err := runFirmware(ctx, firmwareVMD{files: files}, m, store.PSID, refresh, &ready, notify); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation=%v", err)
	}
}
