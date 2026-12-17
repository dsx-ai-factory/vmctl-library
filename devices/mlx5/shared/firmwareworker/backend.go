// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package firmwareworker

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"

	wire "github.com/NVIDIA/vmctl/devices/mlx5/shared/firmware"
	state "github.com/NVIDIA/vmctl/pkg/device/firmware"
)

type Options struct {
	// Resume preserves the running firmware latch while revalidating retained flash.
	Resume      bool
	Catalog     []state.Manifest
	Requests    <-chan wire.Request
	Replies     chan<- wire.Reply
	ReportError func(error)
}

// ParseCatalog binds each permitted transfer to exact opaque bytes and checked
// metadata. It does not stage or activate any image. Only a complete matching
// transfer may supply the backing bytes later.
func ParseCatalog(text, psid string) ([]state.Manifest, error) {
	if text == "" {
		return nil, nil
	}
	if psid == "" || len(psid) > 16 || len(text) > 32768 {
		return nil, fmt.Errorf("invalid firmware catalog profile")
	}
	decoder := json.NewDecoder(bytes.NewBufferString(text))
	decoder.DisallowUnknownFields()
	var catalog []state.Manifest
	if err := decoder.Decode(&catalog); err != nil {
		return nil, err
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return nil, fmt.Errorf("trailing firmware catalog data")
	}
	if len(catalog) == 0 || len(catalog) > 16 {
		return nil, fmt.Errorf("firmware catalog requires 1..16 manifests")
	}
	seen := make(map[string]bool)
	for _, m := range catalog {
		if err := m.Validate(); err != nil {
			return nil, err
		}
		if m.PSID != psid || m.Size > wire.MaxImageBytes || m.Size%4 != 0 || len(m.Components) != 1 {
			return nil, fmt.Errorf("firmware catalog identity, size or component count is unsupported")
		}
		c := m.Components[0]
		version, err := state.ParseVersion(c.Version)
		if err != nil || version[0] > 255 || version[1] > 255 || c.Name != "nic" || c.Offset != 0 || c.Size != m.Size || c.SHA256 != m.SHA256 || seen[m.SHA256] {
			return nil, fmt.Errorf("firmware catalog must describe a unique bounded NIC component")
		}
		seen[m.SHA256] = true
	}
	return catalog, nil
}
func sameManifest(a, b state.Manifest) bool {
	if a.SHA256 != b.SHA256 || a.Size != b.Size || a.PSID != b.PSID || a.Version != b.Version || len(a.Components) != len(b.Components) {
		return false
	}
	for i := range a.Components {
		if a.Components[i] != b.Components[i] {
			return false
		}
	}
	return true
}
func catalogManifest(catalog []state.Manifest, digest string) (state.Manifest, bool) {
	for _, m := range catalog {
		if m.SHA256 == digest {
			return m, true
		}
	}
	return state.Manifest{}, false
}
func validateSelection(catalog []state.Manifest, snapshot state.Snapshot) error {
	if len(catalog) == 0 || snapshot.Active == nil {
		return nil
	}
	known, ok := catalogManifest(catalog, snapshot.Active.SHA256)
	if !ok || !sameManifest(known, *snapshot.Active) {
		return fmt.Errorf("active firmware selection is outside its configured catalog")
	}
	return nil
}
func perform(ctx context.Context, store state.Store, options Options, request wire.Request) (wire.Reply, *state.Snapshot, error) {
	reply := wire.Reply{Epoch: request.Epoch, Operation: request.Operation}
	var snapshot state.Snapshot
	var err error
	switch request.Operation {
	case wire.Stage:
		digest := sha256.Sum256(request.Data)
		reply.Digest = digest
		manifest, ok := catalogManifest(options.Catalog, hex.EncodeToString(digest[:]))
		if !ok || int64(len(request.Data)) != manifest.Size {
			reply.ErrorCode = 2
			return reply, nil, fmt.Errorf("firmware transfer digest %x/size %d is outside its configured catalog", digest, len(request.Data))
		}
		snapshot, err = store.Stage(ctx, manifest, bytes.NewReader(request.Data))
	case wire.Activate:
		reply.Digest = request.Digest
		if _, ok := catalogManifest(options.Catalog, hex.EncodeToString(request.Digest[:])); !ok {
			reply.ErrorCode = 2
			return reply, nil, fmt.Errorf("firmware activation digest is outside its configured catalog")
		}
		snapshot, err = store.Activate(ctx, hex.EncodeToString(request.Digest[:]))
	default:
		err = fmt.Errorf("unsupported firmware operation")
	}
	if err != nil {
		reply.ErrorCode = 1
		return reply, nil, err
	}
	return reply, &snapshot, nil
}
