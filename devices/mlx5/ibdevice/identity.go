// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

// Package ibdevice attaches independent mlx5 InfiniBand HCAs to a virtual cable.
package ibdevice

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"

	"github.com/nvidia-dev/vmctl/devices/mlx5/ib/management"
	"github.com/nvidia-dev/vmctl/internal/diagnostic"
	"github.com/nvidia-dev/vmctl/pkg/device"
)

const identityFile = "ib-identity-v1.bin"
const identitySize = 8 + 4*8 + sha256.Size

func failure(code diagnostic.Code, summary, port string, cause error) error {
	err := &diagnostic.Error{Code: code, Summary: summary, Cause: cause}
	if port != "" {
		err.Fields = []diagnostic.Field{{Label: "attachment port", Value: port}}
	}
	return err
}

func configFor(port string, ids [4]uint64) management.Config {
	base := 0
	if port == "b" {
		base = 2
	}
	return management.Config{NodeGUID: ids[base], PortGUID: ids[base+1], SystemGUID: ids[base],
		DeviceID: 0x1017, Revision: 1, Description: "vmctl InfiniBand HCA " + port}
}

// loadIdentity runs in an attachment worker. The shared lock ensures both HCAs
// see the same atomic identity record while owning distinct node and port GUIDs.
func loadIdentity(ctx context.Context, filesystem device.FileSystem, port string) (management.Config, error) {
	if port != "a" && port != "b" {
		return management.Config{}, failure(diagnostic.CodeInvalidInput, "InfiniBand device requires attachment port a or b", port, nil)
	}
	locked, ok := filesystem.(device.LockedFileSystem)
	if !ok {
		return management.Config{}, failure(diagnostic.CodeUnavailable, "InfiniBand identity requires a locking device filesystem", port, nil)
	}
	var ids [4]uint64
	err := locked.WithLock(ctx, "ib-identity.lock", func() error {
		loaded, err := readIdentity(filesystem)
		if err == nil {
			ids = loaded
			return nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		var random [32]byte
		if _, err := rand.Read(random[:]); err != nil {
			return failure(diagnostic.CodeUnavailable, "Cannot generate InfiniBand identity", port, err)
		}
		for i := range ids {
			ids[i] = binary.BigEndian.Uint64(random[i*8:])
		}
		if err := validateIdentity(ids); err != nil {
			return err
		}
		var record [identitySize]byte
		copy(record[:8], "VMIBID01")
		for i, id := range ids {
			binary.BigEndian.PutUint64(record[8+i*8:], id)
		}
		sum := sha256.Sum256(record[:40])
		copy(record[40:], sum[:])
		return persistIdentity(filesystem, record[:])
	})
	if err != nil {
		code := diagnostic.CodeUnavailable
		var detail *diagnostic.Error
		if errors.As(err, &detail) {
			code = detail.Code
		}
		return management.Config{}, failure(code, "Cannot initialize InfiniBand identity", port, err)
	}
	return configFor(port, ids), nil
}

func validateIdentity(ids [4]uint64) error {
	for i, id := range ids {
		if id == 0 {
			return failure(diagnostic.CodeCorrupt, "InfiniBand identity contains a zero GUID", "", fmt.Errorf("identity index %d", i))
		}
		for j := 0; j < i; j++ {
			if ids[j] == id {
				return failure(diagnostic.CodeCorrupt, "InfiniBand identity contains duplicate GUIDs", "", fmt.Errorf("identity indexes %d and %d", j, i))
			}
		}
	}
	return nil
}

func readIdentity(filesystem device.FileSystem) ([4]uint64, error) {
	var ids [4]uint64
	file, err := filesystem.Open(identityFile)
	if err != nil {
		return ids, failure(diagnostic.CodeUnavailable, "Cannot read InfiniBand identity", "", err)
	}
	record, readErr := io.ReadAll(io.LimitReader(file, identitySize+1))
	if err := errors.Join(readErr, file.Close()); err != nil {
		return ids, failure(diagnostic.CodeUnavailable, "Cannot read InfiniBand identity", "", err)
	}
	if len(record) != identitySize || string(record[:8]) != "VMIBID01" {
		return ids, failure(diagnostic.CodeCorrupt, "Invalid InfiniBand identity record", "", fmt.Errorf("expected version 1 and %d bytes; got %d bytes", identitySize, len(record)))
	}
	sum := sha256.Sum256(record[:40])
	if !bytes.Equal(record[40:], sum[:]) {
		return ids, failure(diagnostic.CodeCorrupt, "InfiniBand identity checksum does not match", "", nil)
	}
	for i := range ids {
		ids[i] = binary.BigEndian.Uint64(record[8+i*8:])
	}
	if err := validateIdentity(ids); err != nil {
		return [4]uint64{}, err
	}
	return ids, nil
}

func persistIdentity(filesystem device.FileSystem, record []byte) error {
	const temporary = identityFile + ".pending"
	file, err := filesystem.OpenFile(temporary, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0600)
	if err != nil {
		return failure(diagnostic.CodeUnavailable, "Cannot stage InfiniBand identity", "", err)
	}
	written, writeErr := file.Write(record)
	if writeErr == nil && written != len(record) {
		writeErr = io.ErrShortWrite
	}
	if writeErr == nil {
		writeErr = file.Sync()
	}
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return failure(diagnostic.CodeUnavailable, "Cannot persist InfiniBand identity", "", err)
	}
	if err := filesystem.Rename(temporary, identityFile); err != nil {
		return failure(diagnostic.CodeUnavailable, "Cannot replace InfiniBand identity", "", err)
	}
	if err := filesystem.Sync("."); err != nil {
		return failure(diagnostic.CodeUnavailable, "Cannot persist InfiniBand identity directory", "", err)
	}
	return nil
}
