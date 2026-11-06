// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: Apache-2.0
package firmwareworker

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	wire "github.com/nvidia-dev/vmctl/devices/mlx5/shared/firmware"
	"github.com/nvidia-dev/vmctl/internal/devicefs"
	"github.com/nvidia-dev/vmctl/pkg/device"
	state "github.com/nvidia-dev/vmctl/pkg/device/firmware"
	"os"
	"testing"
)

func TestBackendAcknowledgesOnlyVerifiedDurableImageSelection(t *testing.T) {
	path := t.TempDir()
	if err := os.Chmod(path, 0700); err != nil {
		t.Fatal(err)
	}
	owner, err := devicefs.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	grant, err := owner.FS()
	if err != nil {
		t.Fatal(err)
	}
	store := state.Store{FS: grant.(device.LockedFileSystem), PSID: "MT_0000001774"}
	data := []byte("12345678abcdefgh")
	digest := sha256.Sum256(data)
	sha := hex.EncodeToString(digest[:])
	manifest := state.Manifest{SHA256: sha, Size: 16, PSID: store.PSID, Version: "82.48.1886", Components: []state.Component{{Name: "nic", Version: "82.48.1886", Size: 16, SHA256: sha}}}
	text, err := json.Marshal([]state.Manifest{manifest})
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := ParseCatalog(string(text), store.PSID)
	if err != nil {
		t.Fatal(err)
	}
	options := Options{Catalog: catalog}
	reply, snapshot, err := perform(t.Context(), store, options, wire.Request{Epoch: 7, Operation: wire.Stage, Data: data})
	if err != nil || reply.ErrorCode != 0 || reply.Digest != digest || snapshot.Active != nil || snapshot.Pending == nil {
		t.Fatalf("stage acknowledgement: %+v %+v %v", reply, snapshot, err)
	}
	if err := owner.Close(); err != nil {
		t.Fatal(err)
	}
	// A new authority instance must recover the real retained bytes and pending
	// manifest before accepting activation, independently of controller memory.
	owner, err = devicefs.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Close()
	grant, err = owner.FS()
	if err != nil {
		t.Fatal(err)
	}
	store.FS = grant.(device.LockedFileSystem)
	reply, snapshot, err = perform(t.Context(), store, options, wire.Request{Epoch: 7, Operation: wire.Activate, Digest: digest})
	if err != nil || reply.ErrorCode != 0 || snapshot.Active == nil || snapshot.Active.SHA256 != sha || snapshot.Pending != nil {
		t.Fatalf("activation acknowledgement: %+v %+v %v", reply, snapshot, err)
	}
	corrupt := append([]byte(nil), data...)
	corrupt[3] ^= 1
	reply, _, err = perform(t.Context(), store, options, wire.Request{Operation: wire.Stage, Data: corrupt})
	if err == nil || reply.ErrorCode != 2 {
		t.Fatal("unconfigured bytes were acknowledged")
	}
	observed, err := store.Read(t.Context(), true)
	if err != nil || observed.Active == nil || observed.Active.SHA256 != sha || observed.Pending != nil {
		t.Fatalf("failed transfer changed active selection: %+v %v", observed, err)
	}
	if _, err := ParseCatalog(string(text)+" []", store.PSID); err == nil {
		t.Fatal("trailing catalog data accepted")
	}
	if _, err := ParseCatalog(string(text), "WRONG_PSID"); err == nil {
		t.Fatal("foreign board catalog accepted")
	}
}
