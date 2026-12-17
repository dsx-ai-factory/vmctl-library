// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package queue

import (
	"encoding/json"
	"os"
	"testing"
)

func TestCheckpointFieldSelectionCoversEveryExecutionField(t *testing.T) {
	read := func(name string, dst any) {
		t.Helper()
		raw, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, dst); err != nil {
			t.Fatal(err)
		}
	}
	var selected map[string][]string
	var omitted map[string]map[string]string
	read("checkpoint_fields.json", &selected)
	read("checkpoint_omitted.json", &omitted)
	for name, typ := range checkpointFieldTypes() {
		fields := map[string]bool{}
		for _, field := range selected[name] {
			if fields[field] {
				t.Fatalf("duplicate %s.%s", name, field)
			}
			fields[field] = true
		}
		for field, reason := range omitted[name] {
			if fields[field] || reason == "" {
				t.Fatalf("unreviewed omission %s.%s", name, field)
			}
			fields[field] = true
		}
		for i := 0; i < typ.NumField(); i++ {
			field := typ.Field(i).Name
			if !fields[field] {
				t.Errorf("new field %s.%s needs an explicit checkpoint persistence decision", name, field)
			}
			delete(fields, field)
		}
		for field := range fields {
			t.Errorf("checkpoint selection references missing field %s.%s", name, field)
		}
	}
}
