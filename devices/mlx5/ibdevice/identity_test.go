// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package ibdevice

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"sync"
	"testing"

	"github.com/nvidia-dev/vmctl/devices/mlx5/ib/management"
	"github.com/nvidia-dev/vmctl/devices/mlx5/internal/testfs"
	"github.com/nvidia-dev/vmctl/pkg/device"
)

func TestIdentityIsAtomicDistinctAndStable(t *testing.T) {
	filesystem := testfs.New(t)
	var configs [2]management.Config
	var errs [2]error
	var group sync.WaitGroup
	for i, port := range []string{"a", "b"} {
		group.Go(func() { configs[i], errs[i] = loadIdentity(t.Context(), filesystem, port) })
	}
	group.Wait()
	for _, err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	seen := map[uint64]bool{}
	for _, config := range configs {
		for _, guid := range []uint64{config.NodeGUID, config.PortGUID} {
			if guid == 0 || seen[guid] {
				t.Fatalf("zero or duplicate GUID: %016x", guid)
			}
			seen[guid] = true
		}
		if config.SystemGUID != config.NodeGUID {
			t.Fatal("independent HCA shared another HCA's system identity")
		}
	}
	for i, port := range []string{"a", "b"} {
		loaded, err := loadIdentity(t.Context(), filesystem, port)
		if err != nil {
			t.Fatal(err)
		}
		if loaded != configs[i] {
			t.Fatalf("identity changed on reopen: %+v vs %+v", loaded, configs[i])
		}
	}
	stat, err := fs.Stat(filesystem, identityFile)
	if err != nil {
		t.Fatal(err)
	}
	if stat.Mode().Perm() != 0600 || stat.Size() != identitySize {
		t.Fatalf("identity metadata: %+v", stat)
	}
}

func writeTestFile(t *testing.T, filesystem device.FileSystem, data []byte) {
	t.Helper()
	file, err := filesystem.OpenFile(identityFile, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0600)
	if err != nil {
		t.Fatal(err)
	}
	n, err := file.Write(data)
	if err == nil && n != len(data) {
		err = io.ErrShortWrite
	}
	if err := errors.Join(err, file.Close()); err != nil {
		t.Fatal(err)
	}
}

func TestCorruptIdentityIsNeverRegenerated(t *testing.T) {
	for _, data := range [][]byte{nil, []byte("old-version"), bytes.Repeat([]byte{1}, identitySize), bytes.Repeat([]byte{1}, 1<<16)} {
		filesystem := testfs.New(t)
		writeTestFile(t, filesystem, data)
		if _, err := loadIdentity(t.Context(), filesystem, "a"); err == nil {
			t.Fatal("corrupt identity accepted")
		}
		after, err := fs.ReadFile(filesystem, identityFile)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(after, data) {
			t.Fatal("corrupt identity was silently replaced")
		}
	}
}

var persistenceFailure = errors.New("injected identity storage failure")

type identityFaultFS struct {
	device.LockedFileSystem
	at string
}
type identityFaultFile struct {
	device.File
	at string
}

func (f *identityFaultFS) OpenFile(name string, flags int, mode fs.FileMode) (device.File, error) {
	if f.at == "open" {
		return nil, persistenceFailure
	}
	file, err := f.LockedFileSystem.OpenFile(name, flags, mode)
	if err != nil {
		return nil, err
	}
	return &identityFaultFile{File: file, at: f.at}, nil
}
func (f *identityFaultFS) Rename(oldname, newname string) error {
	if f.at == "rename" {
		return persistenceFailure
	}
	return f.LockedFileSystem.Rename(oldname, newname)
}
func (f *identityFaultFS) Sync(name string) error {
	if f.at == "directory sync" {
		return persistenceFailure
	}
	return f.LockedFileSystem.Sync(name)
}
func (f *identityFaultFile) Write(data []byte) (int, error) {
	if f.at == "write" {
		return 0, persistenceFailure
	}
	if f.at == "short write" {
		return f.File.Write(data[:len(data)-1])
	}
	return f.File.Write(data)
}
func (f *identityFaultFile) Sync() error {
	if f.at == "file sync" {
		return persistenceFailure
	}
	return f.File.Sync()
}
func (f *identityFaultFile) Close() error {
	err := f.File.Close()
	if f.at == "close" {
		return errors.Join(err, persistenceFailure)
	}
	return err
}

func TestIdentityPersistenceFailuresAreReturned(t *testing.T) {
	for _, at := range []string{"open", "write", "short write", "file sync", "close", "rename", "directory sync"} {
		t.Run(at, func(t *testing.T) {
			filesystem := testfs.New(t)
			locked, ok := filesystem.(device.LockedFileSystem)
			if !ok {
				t.Fatal("test filesystem has no locks")
			}
			faulty := &identityFaultFS{LockedFileSystem: locked, at: at}
			config, err := loadIdentity(t.Context(), faulty, "a")
			if err == nil || config != (management.Config{}) {
				t.Fatalf("failed persistence was acknowledged: %+v %v", config, err)
			}
			cause := persistenceFailure
			if at == "short write" {
				cause = io.ErrShortWrite
			}
			if !errors.Is(err, cause) {
				t.Fatalf("lost storage cause: %v", err)
			}
			var before [4]uint64
			if at == "directory sync" {
				before, err = readIdentity(filesystem)
				if err != nil {
					t.Fatal(err)
				}
			}
			faulty.at = ""
			recovered, err := loadIdentity(t.Context(), faulty, "a")
			if err != nil {
				t.Fatal(err)
			}
			if at == "directory sync" && recovered.NodeGUID != before[0] {
				t.Fatal("published identity changed after failed directory sync")
			}
		})
	}
}

func TestIdentityRequiresLockAndKnownPort(t *testing.T) {
	filesystem := testfs.New(t)
	if _, err := loadIdentity(t.Context(), struct{ device.FileSystem }{filesystem}, "a"); err == nil {
		t.Fatal("unlocked identity initialization accepted")
	}
	if _, err := loadIdentity(t.Context(), filesystem, "host"); err == nil {
		t.Fatal("unknown attachment port accepted")
	}
}
