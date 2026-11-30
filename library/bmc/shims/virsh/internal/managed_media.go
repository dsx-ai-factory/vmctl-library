// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package virsh

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
	"time"

	"github.com/NVIDIA/vmctl/internal/diagnostic"
)

type managedMediaCommand struct{ operation, value string }

func parseManagedMediaCommand(args []string) (command, error) {
	if len(args) < 2 || args[1] != PowerTargetDomain {
		return command{}, invalidArguments("managed media requires the bound power-target domain")
	}
	op := strings.TrimPrefix(args[0], "media-")
	if op == "state" && len(args) == 2 {
		return command{managedMedia: &managedMediaCommand{operation: "list"}}, nil
	}
	if len(args) != 3 || strings.TrimSpace(args[2]) == "" {
		return command{}, invalidArguments("managed media requires an exact media ID or import path")
	}
	switch op {
	case "import", "insert", "eject", "destroy":
		return command{managedMedia: &managedMediaCommand{operation: op, value: args[2]}}, nil
	}
	return command{}, invalidArguments("managed media operation is unsupported")
}

func managedMediaFailure(reason string, err error) error {
	return &diagnostic.Error{Code: diagnostic.CodeUnavailable, Summary: "BMC managed media " + reason, Cause: err}
}

func (c Client) runManagedMediaCommand(ctx context.Context, cmd managedMediaCommand) (output string, result error) {
	request := mediaRequest{Version: mediaProtocolVersion, Operation: cmd.operation, MediaID: cmd.value}
	var payload io.Reader
	if cmd.operation == "import" {
		file, err := os.Open(cmd.value) // #nosec G304 -- The BMC supplies its retained, downloaded installer file.
		if err != nil {
			return "", managedMediaFailure("file cannot be opened", err)
		}
		defer func() {
			if err := file.Close(); err != nil {
				result = errors.Join(result, managedMediaFailure("file cannot be closed", err))
			}
		}()
		info, err := file.Stat()
		if err != nil {
			return "", managedMediaFailure("file cannot be inspected", err)
		}
		if !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > maximumMediaUploadBytes {
			return "", invalidArguments("media import requires a nonempty regular file within the upload limit")
		}
		hash := sha256.New()
		size, err := io.Copy(hash, io.LimitReader(file, maximumMediaUploadBytes+1))
		if err != nil {
			return "", managedMediaFailure("file cannot be hashed", err)
		}
		if size != info.Size() {
			return "", managedMediaFailure("file changed while hashing", nil)
		}
		if _, err := file.Seek(0, io.SeekStart); err != nil {
			return "", managedMediaFailure("file cannot be rewound", err)
		}
		request = mediaRequest{Version: mediaProtocolVersion, Operation: "create", SizeBytes: size, SHA256: hex.EncodeToString(hash.Sum(nil))}
		payload = io.LimitReader(file, size)
		if c.Deadline <= 0 {
			c.Deadline = 300 * time.Second
		}
	}
	response, err := c.sendMediaRequest(ctx, request, payload)
	if err != nil {
		return "", err
	}
	var value any
	if request.Operation == "list" {
		if response.Media == nil {
			return "", managedMediaFailure("list response is missing", nil)
		}
		value = *response.Media
	} else {
		if response.Device == nil || response.Device.ID == "" {
			return "", managedMediaFailure("device response is missing", nil)
		}
		d := response.Device
		if request.Operation == "create" {
			if d.SHA256 != request.SHA256 || d.SizeBytes != request.SizeBytes || d.Inserted {
				return "", managedMediaFailure("import acknowledgement differs from uploaded bytes", nil)
			}
		} else if d.ID != request.MediaID || d.Inserted != (request.Operation == "insert") {
			return "", managedMediaFailure("acknowledgement differs from requested operation", nil)
		}
		value = d
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return "", managedMediaFailure("response cannot be encoded", err)
	}
	return string(encoded) + "\n", nil
}
