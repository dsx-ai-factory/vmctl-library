// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package virsh

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"

	"github.com/NVIDIA/vmctl/internal/diagnostic"
	"github.com/NVIDIA/vmctl/pkg/device/firmware"
)

type firmwareCommand struct{ operation, manifest, payload, digest string }

func parseFirmwareCommand(args []string) (command, error) {
	if len(args) < 2 || args[1] != PowerTargetDomain {
		return command{}, invalidArguments("firmware command requires power-target")
	}
	f := firmwareCommand{operation: args[0]}
	switch args[0] {
	case "firmware-state":
		if len(args) != 2 {
			return command{}, invalidArguments("firmware-state requires only power-target")
		}
	case "firmware-stage":
		if len(args) != 4 || strings.TrimSpace(args[2]) == "" || strings.TrimSpace(args[3]) == "" {
			return command{}, invalidArguments("firmware-stage requires manifest and payload paths")
		}
		f.manifest, f.payload = args[2], args[3]
	case "firmware-activate":
		if len(args) != 3 {
			return command{}, invalidArguments("firmware-activate requires a SHA256 digest")
		}
		digest, err := hex.DecodeString(args[2])
		if err != nil || len(digest) != 32 || strings.ToLower(args[2]) != args[2] {
			return command{}, invalidArguments("firmware-activate requires a lowercase SHA256 digest")
		}
		f.digest = args[2]
	default:
		return command{}, invalidArguments("unsupported firmware command")
	}
	return command{firmware: &f}, nil
}

func (c Client) runFirmwareCommand(ctx context.Context, f firmwareCommand) (output string, result error) {
	request := mediaRequest{Version: mediaProtocolVersion, Operation: f.operation, SHA256: f.digest}
	var payload io.Reader
	if f.operation == "firmware-stage" {
		manifest, err := readFirmwareManifest(f.manifest)
		if err != nil {
			return "", err
		}
		file, err := os.Open(f.payload) // #nosec G304 -- bmc-mock supplies its retained payload path.
		if err != nil {
			return "", firmwareIOError("payload cannot be opened", err)
		}
		defer func() { result = errors.Join(result, firmwareIOError("payload cannot be closed", file.Close())) }()
		info, err := file.Stat()
		if err != nil {
			return "", firmwareIOError("payload cannot be inspected", err)
		}
		if !info.Mode().IsRegular() || info.Size() != manifest.Size {
			return "", invalidArguments("firmware payload must be a regular file matching the manifest size")
		}
		request.Manifest, request.SizeBytes = &manifest, manifest.Size
		payload = io.LimitReader(file, manifest.Size)
	}
	response, err := c.sendMediaRequest(ctx, request, payload)
	if err != nil {
		return "", err
	}
	if response.Firmware == nil {
		return "", firmwareIOError("response is missing state", errors.New("missing firmware snapshot"))
	}
	if err := response.Firmware.Validate(); err != nil {
		return "", firmwareIOError("response state is invalid", err)
	}
	data, err := json.Marshal(response.Firmware)
	if err != nil {
		return "", firmwareIOError("response cannot be encoded", err)
	}
	return string(data) + "\n", nil
}

func readFirmwareManifest(path string) (manifest firmware.Manifest, result error) {
	file, err := os.Open(path) // #nosec G304 -- bmc-mock supplies its generated manifest path.
	if err != nil {
		return manifest, firmwareIOError("manifest cannot be opened", err)
	}
	defer func() { result = errors.Join(result, firmwareIOError("manifest cannot be closed", file.Close())) }()
	data, err := io.ReadAll(io.LimitReader(file, (16<<10)+1))
	if err != nil {
		return manifest, firmwareIOError("manifest cannot be read", err)
	}
	if len(data) > 16<<10 {
		return manifest, invalidArguments("firmware manifest exceeds 16384 bytes")
	}
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&manifest); err != nil {
		return manifest, firmwareIOError("manifest is invalid", err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		if err == nil {
			err = errors.New("manifest contains trailing data")
		}
		return manifest, firmwareIOError("manifest is invalid", err)
	}
	return manifest, manifest.Validate()
}

func firmwareIOError(summary string, err error) error {
	if err == nil {
		return nil
	}
	return &diagnostic.Error{Code: diagnostic.CodeUnavailable, Summary: "BMC firmware " + summary, Cause: err}
}
