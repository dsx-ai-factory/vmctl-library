// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package checkpoint

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"

	"github.com/NVIDIA/vmctl/devices/mlx5/shared/checkpointjson"
)

const wireLimit = 64 << 20
const compressionThreshold = 1 << 20

type compressedState struct {
	Version  int
	Encoding string
	Size     int
	Data     []byte
}

// Small snapshots retain the version-1 JSON format. Version 2 wraps exactly
// that state in gzip; it does not omit or reset any model component.
func encodeState(data json.RawMessage) (json.RawMessage, error) {
	if len(data) > checkpointjson.ExpandedLimit {
		return nil, failure(fmt.Errorf("NIC checkpoint exceeds expanded limit %d: got %d bytes", checkpointjson.ExpandedLimit, len(data)))
	}
	if len(data) < compressionThreshold {
		return data, nil
	}
	var out bytes.Buffer
	w, err := gzip.NewWriterLevel(&out, gzip.BestSpeed)
	if err != nil {
		return nil, failure(err)
	}
	if _, err := w.Write(data); err != nil {
		return nil, failure(err)
	}
	if err := w.Close(); err != nil {
		return nil, failure(err)
	}
	wire, err := json.Marshal(compressedState{Version: 2, Encoding: "gzip", Size: len(data), Data: out.Bytes()})
	if err != nil {
		return nil, failure(err)
	}
	if len(wire) > wireLimit {
		return nil, failure(fmt.Errorf("compressed NIC checkpoint exceeds wire limit %d: got %d bytes (expanded %d)", wireLimit, len(wire), len(data)))
	}
	return wire, nil
}

func decodeState(data json.RawMessage) (json.RawMessage, error) {
	if len(data) > wireLimit {
		return nil, fmt.Errorf("NIC checkpoint exceeds wire limit %d: got %d bytes", wireLimit, len(data))
	}
	var header struct{ Version int }
	if err := json.Unmarshal(data, &header); err != nil {
		return nil, err
	}
	if header.Version == 1 {
		return data, nil
	}
	if header.Version != 2 {
		return nil, fmt.Errorf("unsupported NIC checkpoint version %d", header.Version)
	}
	var s compressedState
	if err := checkpointjson.Decode(data, &s); err != nil {
		return nil, err
	}
	if s.Encoding != "gzip" || s.Size <= 0 || s.Size > checkpointjson.ExpandedLimit {
		return nil, fmt.Errorf("invalid compressed NIC checkpoint encoding %q or expanded size %d (limit %d)", s.Encoding, s.Size, checkpointjson.ExpandedLimit)
	}
	source := bytes.NewReader(s.Data)
	r, err := gzip.NewReader(source)
	if err != nil {
		return nil, err
	}
	r.Multistream(false)
	decoded, readErr := io.ReadAll(io.LimitReader(r, int64(s.Size)+1))
	closeErr := r.Close()
	if readErr != nil {
		return nil, fmt.Errorf("decompress NIC checkpoint: %w", readErr)
	}
	if closeErr != nil {
		return nil, fmt.Errorf("close NIC checkpoint decompressor: %w", closeErr)
	}
	if len(decoded) != s.Size {
		return nil, fmt.Errorf("NIC checkpoint expanded size differs: expected %d, got %d", s.Size, len(decoded))
	}
	if source.Len() != 0 {
		return nil, fmt.Errorf("NIC checkpoint has %d trailing compressed bytes", source.Len())
	}
	return decoded, nil
}
