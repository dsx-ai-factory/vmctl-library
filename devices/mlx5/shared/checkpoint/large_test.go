// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package checkpoint

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"testing"
)

func TestRestoreCompressedNICLargerThanNativeLimit(t *testing.T) {
	for _, field := range []string{"Model", "Data"} {
		t.Run(field, func(t *testing.T) {
			c := fixture(t)
			if err := c.Model.LoadFirmware("82.48.1886", "MT_0000001774", 0); err != nil {
				t.Fatal(err)
			}
			raw, err := c.Serialize()
			if err != nil {
				t.Fatal(err)
			}
			// Keep a valid real model graph while exercising a payload beyond the old
			// native ceiling. Whitespace is part of the encoded model JSON value.
			marker := []byte(`"` + field + `":{`)
			if !bytes.Contains(raw, marker) {
				t.Fatal("fixture model missing")
			}
			large := bytes.Replace(raw, marker, append(bytes.Clone(marker), bytes.Repeat([]byte(" "), 65<<20)...), 1)
			var compressed bytes.Buffer
			w := gzip.NewWriter(&compressed)
			if _, err := w.Write(large); err != nil {
				t.Fatal(err)
			}
			if err := w.Close(); err != nil {
				t.Fatal(err)
			}
			wire, err := json.Marshal(struct {
				Version  int
				Encoding string
				Size     int
				Data     []byte
			}{2, "gzip", len(large), compressed.Bytes()})
			if err != nil {
				t.Fatal(err)
			}
			if len(wire) >= 64<<20 {
				t.Fatal("wire payload exceeds native limit")
			}
			target := fixture(t)
			if err := target.Deserialize(wire); err != nil {
				t.Fatal(err)
			}
			if !target.Restored() || !target.Model.RunningFirmwareLoaded() {
				t.Fatal("large checkpoint lost model state")
			}
		})
	}
}
