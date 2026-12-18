// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/NVIDIA/vmctl/devices/nvidia_gpu/model"
)

const faultUsage = `       nvidia-gpu-tray fault set   [--state-dir DIR] STACK/DEVICE GPU
       nvidia-gpu-tray fault clear [--state-dir DIR] STACK/DEVICE GPU
       nvidia-gpu-tray fault list  [--state-dir DIR] STACK/DEVICE
       GPU is the GPU's index in its tray, 0 to 3. In place of STACK/DEVICE,
       --storage-dir DIR names the tray's device storage directly.`

// runFault fails one GPU of a tray, clears its fault, or lists the tray's
// failed GPUs, by creating, removing or reading the fault markers in the
// tray's device storage (FAULT.md).
func runFault(args []string, stdout io.Writer) error {
	if len(args) == 0 {
		return usageError{usage}
	}
	action := args[0]
	if action != "set" && action != "clear" && action != "list" {
		return usageError{usage}
	}
	flags := flag.NewFlagSet("fault "+action, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	stateDir := flags.String("state-dir", "", "vm state directory that holds the tray's stack")
	storageDir := flags.String("storage-dir", "", "the tray's device storage directory")
	if err := flags.Parse(args[1:]); err != nil {
		return usageError{usage}
	}
	rest := flags.Args()
	// With --storage-dir the tray is already named; otherwise it comes first.
	device := ""
	if *storageDir == "" {
		if len(rest) == 0 {
			return usageError{usage}
		}
		device, rest = rest[0], rest[1:]
	} else if *stateDir != "" {
		return usageError{usage}
	}
	var index uint32
	if action == "list" {
		if len(rest) != 0 {
			return usageError{usage}
		}
	} else {
		if len(rest) != 1 {
			return usageError{usage}
		}
		var err error
		if index, err = gpuIndex(rest[0]); err != nil {
			return err
		}
	}
	storage := *storageDir
	if storage == "" {
		var err error
		if storage, err = trayStorageDirectory(*stateDir, device); err != nil {
			return err
		}
	}
	if err := checkStorage(storage); err != nil {
		return err
	}
	switch action {
	case "set":
		return setFault(storage, index)
	case "clear":
		return clearFault(storage, index)
	}
	failed, err := listFaults(storage)
	if err != nil {
		return err
	}
	for _, index := range failed {
		if _, err := fmt.Fprintln(stdout, index); err != nil {
			return err
		}
	}
	return nil
}

func gpuIndex(value string) (uint32, error) {
	index, err := strconv.ParseUint(value, 10, 32)
	if err != nil || index >= model.GPUs {
		return 0, fmt.Errorf("invalid GPU index\n  expected: an integer from 0 to %d\n  actual: %q", model.GPUs-1, value)
	}
	return uint32(index), nil
}

// inspectStorageField is the field of `vm device inspect --format json` that
// reports a device's storage directory. A Core that predates the field does
// not report it, and the tool then falls back to Core's on-disk layout.
const inspectStorageField = "storage_directory"

// trayStorageDirectory locates the device storage of the tray named by
// reference, a STACK/DEVICE name as `vm device inspect` takes it.
//
// It prefers the directory `vm device inspect` reports in
// inspectStorageField. Without that field it falls back to where Core keeps
// device storage on disk: STATE/devices/ID/files, where STATE is the vm state
// directory and ID the device's id. That fallback is the one place that
// depends on Core's layout, which is its current implementation and not a
// documented interface. It only serves a Core that predates the field; if
// the layout changes there, change the fallback, or pass --storage-dir.
//
// The state directory is --state-dir, else VM_STATE_DIR, else the user's
// default (the user configuration directory's "vm"). A state directory chosen
// by a project's .vm.cfg or by `vm state default` is not followed; name it
// with --state-dir. The same directory is passed to vm, so the device id
// always belongs to the state directory searched.
func trayStorageDirectory(stateDir, reference string) (string, error) {
	if reference == "" || strings.HasPrefix(reference, "-") {
		return "", fmt.Errorf("invalid tray device\n  expected: STACK/DEVICE, as `vm device inspect` takes it\n  actual: %q", reference)
	}
	if stateDir == "" {
		stateDir = os.Getenv("VM_STATE_DIR")
	}
	if stateDir == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			return "", fmt.Errorf("cannot determine the default vm state directory; pass --state-dir or --storage-dir: %w", err)
		}
		stateDir = filepath.Join(base, "vm")
	}
	stateDir, err := filepath.Abs(stateDir)
	if err != nil {
		return "", err
	}
	command := exec.Command("vm", "--state-dir", stateDir, "device", "inspect", "--format", "json", reference)
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	if err := command.Run(); err != nil {
		return "", fmt.Errorf("cannot inspect the tray device\n  device: %s\n  state directory: %s\n  vm: %w\n%s", reference, stateDir, err, strings.TrimSpace(stderr.String()))
	}
	var inspected struct {
		ID         string `json:"id"`
		Descriptor struct {
			Name       string `json:"name"`
			Filesystem bool   `json:"filesystem"`
		} `json:"descriptor"`
	}
	var fields map[string]json.RawMessage
	if err := errors.Join(json.Unmarshal(stdout.Bytes(), &inspected), json.Unmarshal(stdout.Bytes(), &fields)); err != nil {
		return "", fmt.Errorf("cannot read `vm device inspect` output for %s: %w", reference, err)
	}
	if inspected.Descriptor.Name != "nvidia_gpu" {
		return "", fmt.Errorf("not a simulated GPU tray\n  device: %s\n  expected: a device built from nvidia_gpu\n  actual: %q", reference, inspected.Descriptor.Name)
	}
	if !inspected.Descriptor.Filesystem {
		return "", fmt.Errorf("the tray has no device storage, so its GPUs cannot be failed\n  device: %s\n  cause: the tray was created from a release without fault injection\n  remedy: recreate the tray from this release, for example with `vm stack down` and `vm stack up`", reference)
	}
	if reported, ok := fields[inspectStorageField]; ok {
		var directory string
		if err := json.Unmarshal(reported, &directory); err != nil || !filepath.IsAbs(directory) {
			return "", fmt.Errorf("`vm device inspect` reported an unusable storage directory for %s\n  field: %s\n  expected: an absolute path\n  actual: %s", reference, inspectStorageField, reported)
		}
		return filepath.Clean(directory), nil
	}
	if id := inspected.ID; id == "" || id == "." || id == ".." || filepath.Base(id) != id {
		return "", fmt.Errorf("`vm device inspect` reported an unusable device id for %s: %q", reference, id)
	}
	return filepath.Join(stateDir, "devices", inspected.ID, "files"), nil
}

// checkStorage requires existing storage. The tool never creates it: Core
// owns the directory, and creating it would hide a wrong path.
func checkStorage(storage string) error {
	info, err := os.Stat(storage)
	if err == nil && info.IsDir() {
		return nil
	}
	cause := "not a directory"
	if err != nil {
		cause = err.Error()
	}
	return fmt.Errorf("the tray's device storage is not available\n  directory: %s\n  cause: %s\n  remedy: check --state-dir, or name the storage with --storage-dir; a tray created from a release without fault injection must be recreated", storage, cause)
}

// markerState reports whether the marker of the GPU at index exists. Only a
// regular file is a marker; a symbolic link or anything else in its place is
// an error and is never followed, replaced or removed.
func markerState(storage string, index uint32) (path string, exists bool, err error) {
	path = filepath.Join(storage, model.FaultMarker(index))
	info, err := os.Lstat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return path, false, nil
	case err != nil:
		return path, false, err
	case !info.Mode().IsRegular():
		return path, false, fmt.Errorf("the fault marker is not a regular file; remove it by hand\n  marker: %s\n  type: %s", path, info.Mode().Type())
	}
	return path, true, nil
}

// setFault creates the marker. O_EXCL makes creation atomic and never
// follows a symbolic link; a marker that already exists is left alone.
func setFault(storage string, index uint32) error {
	path, exists, err := markerState(storage, index)
	if err != nil || exists {
		return err
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, fs.ErrExist) {
		// Created since the check; accept it only if it is a marker.
		_, _, err = markerState(storage, index)
		return err
	}
	if err != nil {
		return err
	}
	return file.Close()
}

func clearFault(storage string, index uint32) error {
	path, exists, err := markerState(storage, index)
	if err != nil || !exists {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func listFaults(storage string) ([]uint32, error) {
	var failed []uint32
	for index := uint32(0); index < model.GPUs; index++ {
		_, exists, err := markerState(storage, index)
		if err != nil {
			return nil, err
		}
		if exists {
			failed = append(failed, index)
		}
	}
	return failed, nil
}
