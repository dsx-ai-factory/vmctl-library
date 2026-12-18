// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/NVIDIA/vmctl/devices/nvidia_gpu/model"
)

func fault(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	err := run(append([]string{"fault"}, args...), &out)
	return out.String(), err
}

func mustFault(t *testing.T, args ...string) string {
	t.Helper()
	out, err := fault(t, args...)
	if err != nil {
		t.Fatalf("fault %q: %v", args, err)
	}
	return out
}

func entries(t *testing.T, directory string) string {
	t.Helper()
	list, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, len(list))
	for i, entry := range list {
		names[i] = entry.Name()
	}
	return strings.Join(names, " ")
}

// fakeVM puts a vm on PATH that records its arguments and prints output as
// `vm device inspect` would, or fails when output is empty.
func fakeVM(t *testing.T, output string) (argumentsFile string) {
	t.Helper()
	directory := t.TempDir()
	argumentsFile = filepath.Join(directory, "arguments")
	outputFile := filepath.Join(directory, "output")
	if err := os.WriteFile(outputFile, []byte(output), 0o600); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > '" + argumentsFile + "'\n" +
		"if [ ! -s '" + outputFile + "' ]; then echo 'device not found' >&2; exit 1; fi\ncat '" + outputFile + "'\n"
	if err := os.WriteFile(filepath.Join(directory, "vm"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", directory+string(os.PathListSeparator)+os.Getenv("PATH"))
	return argumentsFile
}

func inspectJSON(id, name string, filesystem bool) string {
	storage := ""
	if filesystem {
		storage = `"filesystem": true, `
	}
	return `{"phase": "attached", "id": "` + id + `", "name": "tray", "stack": "lab", "descriptor": {` +
		storage + `"abi": 2, "name": "` + name + `", "ports": {}}, "ports": []}`
}

func TestFaultSetClearList(t *testing.T) {
	storage := t.TempDir()
	if out := mustFault(t, "list", "--storage-dir", storage); out != "" {
		t.Fatalf("list on a tray without faults printed %q", out)
	}
	mustFault(t, "set", "--storage-dir", storage, "2")
	mustFault(t, "set", "--storage-dir", storage, "0")
	// The marker is the file the device watches, owner-only and empty.
	for _, index := range []uint32{0, 2} {
		info, err := os.Lstat(filepath.Join(storage, model.FaultMarker(index)))
		if err != nil {
			t.Fatal(err)
		}
		if !info.Mode().IsRegular() || info.Mode().Perm() != 0o600 || info.Size() != 0 {
			t.Fatalf("marker %d: mode %v, size %d", index, info.Mode(), info.Size())
		}
	}
	if got := entries(t, storage); got != "fault-gpu0 fault-gpu2" {
		t.Fatalf("storage holds %q", got)
	}
	if out := mustFault(t, "list", "--storage-dir", storage); out != "0\n2\n" {
		t.Fatalf("list printed %q, want the failed indexes one per line", out)
	}
	mustFault(t, "clear", "--storage-dir", storage, "2")
	if out := mustFault(t, "list", "--storage-dir", storage); out != "0\n" {
		t.Fatalf("list after clearing GPU 2 printed %q", out)
	}
	mustFault(t, "clear", "--storage-dir", storage, "0")
	if got := entries(t, storage); got != "" {
		t.Fatalf("storage after clearing every fault holds %q", got)
	}
}

func TestFaultSetAndClearAreIdempotent(t *testing.T) {
	storage := t.TempDir()
	mustFault(t, "clear", "--storage-dir", storage, "1")
	if got := entries(t, storage); got != "" {
		t.Fatalf("clearing an absent fault left %q", got)
	}
	marker := filepath.Join(storage, model.FaultMarker(1))
	mustFault(t, "set", "--storage-dir", storage, "1")
	// A marker that already exists is left alone, content included.
	if err := os.WriteFile(marker, []byte("note"), 0o600); err != nil {
		t.Fatal(err)
	}
	mustFault(t, "set", "--storage-dir", storage, "1")
	if content, err := os.ReadFile(marker); err != nil || string(content) != "note" {
		t.Fatalf("setting an existing fault rewrote the marker: %q, %v", content, err)
	}
	mustFault(t, "clear", "--storage-dir", storage, "1")
	mustFault(t, "clear", "--storage-dir", storage, "1")
}

func TestFaultRejectsInvalidIndex(t *testing.T) {
	storage := t.TempDir()
	for _, index := range []string{"4", "x", "1.0", "", "0x1", "99999999999"} {
		for _, action := range []string{"set", "clear"} {
			_, err := fault(t, action, "--storage-dir", storage, index)
			want := "invalid GPU index\n  expected: an integer from 0 to 3\n  actual: \"" + index + "\""
			if err == nil || err.Error() != want {
				t.Fatalf("fault %s %q error = %v, want %q", action, index, err, want)
			}
		}
	}
	if got := entries(t, storage); got != "" {
		t.Fatalf("an invalid index left %q", got)
	}
}

func TestFaultUsage(t *testing.T) {
	storage := t.TempDir()
	for _, args := range [][]string{
		nil, {"bogus"}, {"set"}, {"set", "lab/tray"}, {"set", "lab/tray", "1", "extra"}, {"clear"},
		{"list"}, {"list", "lab/tray", "1"}, {"list", "--storage-dir", storage, "1"},
		{"set", "--storage-dir", storage}, {"set", "--storage-dir", storage, "lab/tray", "1"},
		{"set", "--storage-dir", storage, "--state-dir", storage, "1"}, {"set", "--bogus", "lab/tray", "1"},
	} {
		if _, err := fault(t, args...); err == nil {
			t.Fatalf("fault %q succeeded", args)
		} else if _, ok := err.(usageError); !ok {
			t.Fatalf("fault %q error = %v, want usage", args, err)
		}
	}
}

// The tool never creates the storage directory: a wrong path must fail.
func TestFaultRequiresExistingStorage(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "devices", "0123", "files")
	for _, args := range [][]string{{"set", "--storage-dir", missing, "1"}, {"clear", "--storage-dir", missing, "1"}, {"list", "--storage-dir", missing}} {
		_, err := fault(t, args...)
		if err == nil || !strings.Contains(err.Error(), "the tray's device storage is not available\n  directory: "+missing) ||
			!strings.Contains(err.Error(), "must be recreated") {
			t.Fatalf("fault %q error = %v", args, err)
		}
	}
	if _, err := os.Lstat(filepath.Dir(missing)); !os.IsNotExist(err) {
		t.Fatalf("the tool created part of the storage path: %v", err)
	}
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := fault(t, "list", "--storage-dir", file); err == nil || !strings.Contains(err.Error(), "cause: not a directory") {
		t.Fatalf("storage that is a file: %v", err)
	}
}

// A symbolic link in a marker's place is never followed, replaced or removed.
func TestFaultRefusesSymlinkMarker(t *testing.T) {
	storage := t.TempDir()
	target := filepath.Join(t.TempDir(), "target")
	marker := filepath.Join(storage, model.FaultMarker(3))
	for _, existing := range []bool{false, true} {
		if existing {
			if err := os.WriteFile(target, []byte("keep"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Symlink(target, marker); err != nil {
			t.Fatal(err)
		}
		for _, args := range [][]string{{"set", "--storage-dir", storage, "3"}, {"clear", "--storage-dir", storage, "3"}, {"list", "--storage-dir", storage}} {
			if _, err := fault(t, args...); err == nil || !strings.Contains(err.Error(), "the fault marker is not a regular file") {
				t.Fatalf("existing target %v: fault %q error = %v", existing, args, err)
			}
		}
		if info, err := os.Lstat(marker); err != nil || info.Mode()&os.ModeSymlink == 0 {
			t.Fatalf("the symbolic link was replaced or removed: %v", err)
		}
		if content, err := os.ReadFile(target); existing && (err != nil || string(content) != "keep") {
			t.Fatalf("the link's target was changed: %q, %v", content, err)
		} else if !existing && !os.IsNotExist(err) {
			t.Fatalf("the link's target was created: %v", err)
		}
		if err := os.Remove(marker); err != nil {
			t.Fatal(err)
		}
	}
}

func TestFaultLocatesStorageThroughVM(t *testing.T) {
	state := t.TempDir()
	storage := filepath.Join(state, "devices", "5f2c9d", "files")
	if err := os.MkdirAll(storage, 0o700); err != nil {
		t.Fatal(err)
	}
	arguments := fakeVM(t, inspectJSON("5f2c9d", "nvidia_gpu", true))
	wantArguments := "--state-dir\n" + state + "\ndevice\ninspect\n--format\njson\nlab/tray\n"
	checkArguments := func() {
		t.Helper()
		if got, err := os.ReadFile(arguments); err != nil || string(got) != wantArguments {
			t.Fatalf("vm was run with %q (%v), want %q", got, err, wantArguments)
		}
	}

	mustFault(t, "set", "--state-dir", state, "lab/tray", "1")
	checkArguments()
	if got := entries(t, storage); got != "fault-gpu1" {
		t.Fatalf("storage holds %q", got)
	}
	// VM_STATE_DIR selects the state directory when --state-dir is absent.
	t.Setenv("VM_STATE_DIR", state)
	if out := mustFault(t, "list", "lab/tray"); out != "1\n" {
		t.Fatalf("list printed %q", out)
	}
	checkArguments()
	mustFault(t, "clear", "lab/tray", "1")
	if got := entries(t, storage); got != "" {
		t.Fatalf("storage after clear holds %q", got)
	}
	// --state-dir wins over VM_STATE_DIR, and vm is told the same directory.
	other := t.TempDir()
	if _, err := fault(t, "list", "--state-dir", other, "lab/tray"); err == nil ||
		!strings.Contains(err.Error(), "directory: "+filepath.Join(other, "devices", "5f2c9d", "files")) {
		t.Fatalf("list in a state directory without the device: %v", err)
	}
	if got, _ := os.ReadFile(arguments); !strings.HasPrefix(string(got), "--state-dir\n"+other+"\n") {
		t.Fatalf("vm was run with %q", got)
	}
}

// Without --state-dir and VM_STATE_DIR the default is the user
// configuration directory's vm, as vm itself defaults.
func TestFaultDefaultStateDirectory(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VM_STATE_DIR", "")
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	configuration, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	storage := filepath.Join(configuration, "vm", "devices", "77aa", "files")
	if err := os.MkdirAll(storage, 0o700); err != nil {
		t.Fatal(err)
	}
	fakeVM(t, inspectJSON("77aa", "nvidia_gpu", true))
	mustFault(t, "set", "lab/tray", "3")
	if got := entries(t, storage); got != "fault-gpu3" {
		t.Fatalf("default storage holds %q", got)
	}
}

func TestFaultLookupFailures(t *testing.T) {
	state := t.TempDir()
	for _, tt := range []struct {
		name, output, want string
	}{
		{"tray from a release without storage", inspectJSON("5f2c9d", "nvidia_gpu", false),
			"the tray has no device storage, so its GPUs cannot be failed\n  device: lab/tray\n  cause: the tray was created from a release without fault injection\n  remedy: recreate the tray from this release, for example with `vm stack down` and `vm stack up`"},
		{"another device", inspectJSON("5f2c9d", "rshim", true), "not a simulated GPU tray\n  device: lab/tray"},
		{"id that is a path", inspectJSON("../5f2c9d", "nvidia_gpu", true), "reported an unusable device id"},
		{"empty id", inspectJSON("", "nvidia_gpu", true), "reported an unusable device id"},
		{"output that is not JSON", "ID  5f2c9d", "cannot read `vm device inspect` output for lab/tray"},
		{"several devices", "[" + inspectJSON("a", "nvidia_gpu", true) + "]", "cannot read `vm device inspect` output for lab/tray"},
		{"vm fails", "", "cannot inspect the tray device\n  device: lab/tray\n  state directory: " + state},
	} {
		t.Run(tt.name, func(t *testing.T) {
			fakeVM(t, tt.output)
			_, err := fault(t, "set", "--state-dir", state, "lab/tray", "1")
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want it to contain %q", err, tt.want)
			}
		})
	}
	if got := entries(t, state); got != "" {
		t.Fatalf("a failed lookup created %q in the state directory", got)
	}
	// A reference that vm would read as an option is refused before vm runs.
	arguments := fakeVM(t, inspectJSON("5f2c9d", "nvidia_gpu", true))
	if _, err := fault(t, "list", "--state-dir", state, "--", "--format=text"); err == nil || !strings.Contains(err.Error(), "invalid tray device") {
		t.Fatalf("option-like reference: %v", err)
	}
	if _, err := os.Stat(arguments); !os.IsNotExist(err) {
		t.Fatal("vm was run for an option-like reference")
	}
}

// Once vm reports the storage directory, the tool uses it and not the
// layout below the state directory.
func TestFaultPrefersReportedStorageDirectory(t *testing.T) {
	state := t.TempDir()
	layout := filepath.Join(state, "devices", "5f2c9d", "files")
	reported := filepath.Join(t.TempDir(), "elsewhere")
	for _, directory := range []string{layout, reported} {
		if err := os.MkdirAll(directory, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	withField := func(value string) string {
		return strings.Replace(inspectJSON("5f2c9d", "nvidia_gpu", true), `{"phase"`, `{"`+inspectStorageField+`": `+value+`, "phase"`, 1)
	}
	fakeVM(t, withField(`"`+reported+`"`))
	mustFault(t, "set", "--state-dir", state, "lab/tray", "2")
	if got := entries(t, reported); got != "fault-gpu2" {
		t.Fatalf("reported storage holds %q", got)
	}
	if got := entries(t, layout); got != "" {
		t.Fatalf("the layout fallback was used although vm reported the directory: %q", got)
	}
	if out := mustFault(t, "list", "--state-dir", state, "lab/tray"); out != "2\n" {
		t.Fatalf("list printed %q", out)
	}
	// Without the field the same tray is found through the layout.
	fakeVM(t, inspectJSON("5f2c9d", "nvidia_gpu", true))
	mustFault(t, "set", "--state-dir", state, "lab/tray", "0")
	if got := entries(t, layout); got != "fault-gpu0" {
		t.Fatalf("layout storage holds %q", got)
	}
	// A reported directory that cannot be used is an error, never a fallback.
	for _, value := range []string{`"relative/files"`, `""`, `null`, `7`} {
		fakeVM(t, withField(value))
		_, err := fault(t, "set", "--state-dir", state, "lab/tray", "1")
		if err == nil || !strings.Contains(err.Error(), "reported an unusable storage directory for lab/tray\n  field: storage_directory") {
			t.Fatalf("reported %s: error = %v", value, err)
		}
	}
	if got := entries(t, layout); got != "fault-gpu0" {
		t.Fatalf("an unusable reported directory fell back to the layout: %q", got)
	}
	// A tray without device storage is refused whatever vm reports.
	fakeVM(t, strings.Replace(inspectJSON("5f2c9d", "nvidia_gpu", false), `{"phase"`, `{"storage_directory": "`+reported+`", "phase"`, 1))
	if _, err := fault(t, "set", "--state-dir", state, "lab/tray", "1"); err == nil || !strings.Contains(err.Error(), "the tray has no device storage") {
		t.Fatalf("tray without storage: %v", err)
	}
}
