// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

// Package checkpointjson decodes a single bounded checkpoint component.
package checkpointjson

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"strings"
)

func Decode(data []byte, dst any) error {
	return DecodeBounded(data, dst, 64<<20)
}

// ExpandedLimit bounds a complete, decompressed NIC/model graph. Other
// components retain Decode's 64 MiB ceiling.
const ExpandedLimit = 256 << 20

func DecodeBounded(data []byte, dst any, limit int) error {
	if limit <= 0 || limit > ExpandedLimit {
		return fmt.Errorf("invalid checkpoint decode limit %d", limit)
	}
	if len(data) > limit {
		return fmt.Errorf("checkpoint component exceeds %d bytes: got %d", limit, len(data))
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(dst); err != nil {
		return err
	}
	var extra any
	if err := d.Decode(&extra); err != io.EOF {
		return fmt.Errorf("expected one checkpoint JSON value")
	}
	// Every non-optional field emitted by the codec must be present. A
	// truncated object must not silently become a valid all-zero device.
	typ := reflect.TypeOf(dst)
	if typ.Kind() == reflect.Pointer && typ.Elem().Kind() == reflect.Struct {
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(data, &fields); err != nil {
			return err
		}
		typ = typ.Elem()
		for i := 0; i < typ.NumField(); i++ {
			field := typ.Field(i)
			if !field.IsExported() {
				continue
			}
			tag := strings.Split(field.Tag.Get("json"), ",")
			if tag[0] == "-" || strings.Contains(field.Tag.Get("json"), ",omitempty") {
				continue
			}
			name := field.Name
			if tag[0] != "" {
				name = tag[0]
			}
			if _, ok := fields[name]; !ok {
				return fmt.Errorf("checkpoint is missing field %s", name)
			}
		}
	}
	return nil
}
