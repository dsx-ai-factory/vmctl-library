// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"

	"github.com/NVIDIA/vmctl/devices/nvidia_gpu/model"
)

// brokenFS fails every open, as storage that cannot be read.
type brokenFS struct{}

func (brokenFS) Open(name string) (fs.File, error) {
	return nil, &fs.PathError{Op: "open", Path: name, Err: errors.New("input/output error")}
}

func healthOf(h *model.Health) (uint32, uint32) { return h.Snapshot() }

func TestFaultMarkerNamesTheGPU(t *testing.T) {
	for index, want := range []string{"fault-gpu0", "fault-gpu1", "fault-gpu2", "fault-gpu3"} {
		if got := faultMarker(uint32(index)); got != want {
			t.Fatalf("faultMarker(%d) = %q, want %q", index, got, want)
		}
	}
}

func TestFaultFollowsItsOwnMarkerOnly(t *testing.T) {
	storage := fstest.MapFS{}
	watches := make([]*faultWatch, model.GPUs)
	for i := range watches {
		watches[i] = newFaultWatch(model.NewHealth(), uint32(i))
		watches[i].files = storage
	}
	check := func() {
		for _, w := range watches {
			w.check()
		}
	}
	check()
	for i, w := range watches {
		if state, generation := healthOf(w.health); state != model.HealthOK || generation != 0 {
			t.Fatalf("GPU %d without a marker: health %d, generation %d", i, state, generation)
		}
	}
	// Unrelated files, and a marker for a GPU the tray does not have, fail nothing.
	storage["fault-gpu4"] = &fstest.MapFile{}
	storage["fault-gpu"] = &fstest.MapFile{}
	storage["notes"] = &fstest.MapFile{Data: []byte("fault-gpu1")}
	check()
	for i, w := range watches {
		if state, _ := healthOf(w.health); state != model.HealthOK {
			t.Fatalf("GPU %d failed without its marker", i)
		}
	}
	storage["fault-gpu1"] = &fstest.MapFile{}
	check()
	check()
	for i, w := range watches {
		state, generation := healthOf(w.health)
		want, wantGeneration := model.HealthOK, uint32(0)
		if i == 1 {
			want, wantGeneration = model.HealthFailed, 1
		}
		if state != want || generation != wantGeneration {
			t.Fatalf("GPU %d with fault-gpu1 present: health %d, generation %d", i, state, generation)
		}
	}
	delete(storage, "fault-gpu1")
	check()
	if state, generation := healthOf(watches[1].health); state != model.HealthOK || generation != 2 {
		t.Fatalf("GPU 1 after clearing: health %d, generation %d", state, generation)
	}
}

// A storage error must neither inject nor clear a fault.
func TestFaultUnreadableMarkerKeepsHealth(t *testing.T) {
	w := newFaultWatch(model.NewHealth(), 2)
	w.files = brokenFS{}
	w.check()
	if state, generation := healthOf(w.health); state != model.HealthOK || generation != 0 {
		t.Fatalf("unreadable storage changed a healthy GPU: health %d, generation %d", state, generation)
	}
	w.files = fstest.MapFS{"fault-gpu2": &fstest.MapFile{}}
	w.check()
	w.files = brokenFS{}
	w.check()
	if state, generation := healthOf(w.health); state != model.HealthFailed || generation != 1 {
		t.Fatalf("unreadable storage changed a failed GPU: health %d, generation %d", state, generation)
	}
}

func TestFaultWatchWithoutStorageDoesNotStart(t *testing.T) {
	cancel, finished := newFaultWatch(model.NewHealth(), 0).start()
	if cancel != nil || finished != nil {
		t.Fatal("a watcher without storage started")
	}
}

// The worker applies a marker already present when it starts, follows
// changes made while it runs, and stops when cancelled.
func TestFaultWorkerFollowsStorageAtRuntime(t *testing.T) {
	directory := t.TempDir()
	marker := filepath.Join(directory, faultMarker(3))
	if err := os.WriteFile(marker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	w := newFaultWatch(model.NewHealth(), 3)
	w.files = os.DirFS(directory)
	cancel, finished := w.start()
	stopped := false
	defer func() {
		if !stopped {
			cancel()
			<-finished
		}
	}()
	waitFor := func(want uint32, what string) {
		t.Helper()
		deadline := time.Now().Add(10 * faultPoll)
		for time.Now().Before(deadline) {
			if state, _ := healthOf(w.health); state == want {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("GPU health did not become %d %s", want, what)
	}
	waitFor(model.HealthFailed, "with the marker present at start")
	if err := os.Remove(marker); err != nil {
		t.Fatal(err)
	}
	waitFor(model.HealthOK, "after the marker was removed")
	if err := os.WriteFile(marker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	waitFor(model.HealthFailed, "after the marker was created again")
	if _, generation := healthOf(w.health); generation != 3 {
		t.Fatalf("health generation after fail, clear, fail = %d, want 3", generation)
	}
	cancel()
	<-finished
	stopped = true
	if err := os.Remove(marker); err != nil {
		t.Fatal(err)
	}
	time.Sleep(faultPoll + faultPoll/2)
	if state, _ := healthOf(w.health); state != model.HealthFailed {
		t.Fatal("a stopped watcher still followed the marker")
	}
}
