// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package main

import (
	"context"
	"errors"
	"github.com/NVIDIA/vmctl/devices/connectx9/model"
	firmwareworker "github.com/NVIDIA/vmctl/devices/mlx5/shared/firmwareworker"
	"github.com/NVIDIA/vmctl/pkg/device"
	"log"
	"sync/atomic"
)

func startFirmware(vmd device.VMD, m *model.Model, psid string, refresh <-chan struct{}, ready *atomic.Bool, notifier device.Notifier, options ...firmwareworker.Options) (context.CancelFunc, <-chan struct{}) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		if err := runFirmware(ctx, vmd, m, psid, refresh, ready, notifier, options...); err != nil && !errors.Is(err, context.Canceled) {
			log.Printf("connectx9 modeled firmware: %v", err)
		}
	}()
	return cancel, done
}
func runFirmware(ctx context.Context, vmd device.VMD, m *model.Model, psid string, refresh <-chan struct{}, ready *atomic.Bool, notifier device.Notifier, options ...firmwareworker.Options) error {
	return firmwareworker.Run(ctx, vmd, m, psid, refresh, ready, notifier, options...)
}
