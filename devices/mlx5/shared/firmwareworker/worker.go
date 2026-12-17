// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
// Package firmwareworker binds verified persistent flash authority to a device's
// modeled metadata. It never executes stored firmware payloads.
package firmwareworker

import (
	"context"
	"fmt"
	"sync/atomic"
	"time"

	wire "github.com/NVIDIA/vmctl/devices/mlx5/shared/firmware"
	"github.com/NVIDIA/vmctl/internal/diagnostic"
	"github.com/NVIDIA/vmctl/pkg/device"
	"github.com/NVIDIA/vmctl/pkg/device/firmware"
)

type Latch interface {
	FirmwareToken() uint64
	LoadFirmware(version, psid string, token uint64) error
}
type burnedObserver interface {
	LoadBurnedFirmware(version, psid string, size uint32) error
}

// Run performs filesystem work outside serialized register callbacks. Running
// metadata is latched on attach/reset; burned metadata follows durable selection.
// A content-addressed payload is verified before first observation or whenever
// the selected digest changes. The trusted Store never mutates an existing blob.
func Run(ctx context.Context, vmd device.VMD, m Latch, psid string, refresh <-chan struct{}, ready *atomic.Bool, notifier device.Notifier, configs ...Options) error {
	if len(configs) > 1 {
		return fmt.Errorf("only one firmware worker configuration is supported")
	}
	options := Options{}
	if len(configs) == 1 {
		options = configs[0]
	}
	if (options.Requests == nil) != (options.Replies == nil) {
		return fmt.Errorf("firmware request/reply channels must be paired")
	}
	grant, err := vmd.FS()
	if err != nil {
		return err
	}
	locked, ok := grant.(device.LockedFileSystem)
	if !ok {
		return &diagnostic.Error{Code: diagnostic.CodeUnavailable, Summary: "modeled firmware filesystem does not support board transaction locking"}
	}
	store := firmware.Store{FS: locked, PSID: psid}
	var verifiedDigest string
	publish := func(snapshot firmware.Snapshot, reset bool, token uint64) error {
		if err := validateSelection(options.Catalog, snapshot); err != nil {
			return err
		}
		version := "0.0.0"
		size := uint32(0)
		if snapshot.Active != nil {
			found := false
			for _, c := range snapshot.Active.Components {
				if c.Name == "nic" {
					if c.Size > int64(^uint32(0)) {
						return fmt.Errorf("NIC component is too large")
					}
					version = c.Version
					size = uint32(c.Size)
					found = true
				}
			}
			if !found {
				return &diagnostic.Error{Code: diagnostic.CodeUnavailable, Summary: "modeled active flash has no NIC component"}
			}
			verifiedDigest = snapshot.Active.SHA256
		} else {
			verifiedDigest = ""
		}
		if reset {
			if err := m.LoadFirmware(version, psid, token); err != nil {
				return err
			}
		}
		if observer, ok := m.(burnedObserver); ok {
			if err := observer.LoadBurnedFirmware(version, psid, size); err != nil {
				return err
			}
		}
		return nil
	}
	reload := func(reset bool) error {
		token := m.FirmwareToken()
		snapshot, err := store.Read(ctx, reset)
		if err != nil {
			return err
		}
		digest := ""
		if snapshot.Active != nil {
			digest = snapshot.Active.SHA256
		}
		if !reset && digest != verifiedDigest {
			snapshot, err = store.Read(ctx, true)
			if err != nil {
				return err
			}
		}
		return publish(snapshot, reset, token)
	}
	if err := reload(!options.Resume); err != nil {
		return err
	}
	ready.Store(true)
	notifier.Notify()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-refresh:
			if err := reload(true); err != nil {
				return err
			}
			notifier.Notify()
		case <-ticker.C:
			if err := reload(false); err != nil {
				return err
			}
		case request := <-options.Requests:
			reply, snapshot, err := perform(ctx, store, options, request)
			if err != nil && options.ReportError != nil {
				options.ReportError(err)
			}
			if snapshot != nil && request.Operation == wire.Activate {
				// Activate verified this exact retained blob before committing its manifest.
				if err := publish(*snapshot, false, 0); err != nil {
					reply.ErrorCode = 1
					if options.ReportError != nil {
						options.ReportError(err)
					}
				}
			}
			select {
			case options.Replies <- reply:
			case <-ctx.Done():
				return ctx.Err()
			}
			notifier.Notify()
		}
	}
}
