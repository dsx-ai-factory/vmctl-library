// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"time"

	"github.com/NVIDIA/vmctl/devices/nvidia_gpu/model"
)

// faultPoll is how often a GPU looks for its fault marker.
const faultPoll = time.Second

// faultMarker names the file in the tray's device storage whose presence
// fails the GPU at index (FAULT.md).
func faultMarker(index uint32) string { return fmt.Sprintf("fault-gpu%d", index) }

// faultWatch follows one GPU's fault marker in the tray's device storage.
// The marker is the whole state: the GPU is failed exactly while it exists.
// All file I/O happens in the worker, never in a register callback.
type faultWatch struct {
	health *model.Health
	files  fs.FS
	marker string
	// unreadable is the last marker read error, logged once per distinct text.
	unreadable string
}

func newFaultWatch(health *model.Health, index uint32) *faultWatch {
	return &faultWatch{health: health, marker: faultMarker(index)}
}

// check applies the marker's presence to the GPU's health. A marker that
// cannot be read leaves the health as it was: a storage error neither
// injects nor clears a fault.
func (w *faultWatch) check() {
	_, err := fs.Stat(w.files, w.marker)
	switch {
	case err == nil:
		w.unreadable = ""
		if w.health.Set(true) {
			log.Printf("nvidia_gpu %s: fault injected, GPU failed", w.marker)
		}
	case errors.Is(err, fs.ErrNotExist):
		w.unreadable = ""
		if w.health.Set(false) {
			log.Printf("nvidia_gpu %s: fault cleared, GPU ok", w.marker)
		}
	default:
		if text := err.Error(); text != w.unreadable {
			w.unreadable = text
			log.Printf("nvidia_gpu %s: cannot read the fault marker, keeping the current health: %v", w.marker, err)
		}
	}
}

// start runs the watcher until cancelled. It checks once immediately, so a
// marker left in place fails the GPU again as soon as it attaches.
func (w *faultWatch) start() (context.CancelFunc, <-chan struct{}) {
	if w.files == nil {
		return nil, nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		ticker := time.NewTicker(faultPoll)
		defer ticker.Stop()
		for {
			w.check()
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
	return cancel, finished
}
