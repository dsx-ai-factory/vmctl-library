// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"os"
	"testing"
)

func FuzzDecodeRequest(f *testing.F) {
	data, err := os.ReadFile("testdata/flexio-26.01.3154.json")
	if err != nil {
		f.Fatal(err)
	}
	var fixture struct {
		Records []struct {
			Input      string
			OutputSize int `json:"output_size"`
		}
	}
	if err := json.Unmarshal(data, &fixture); err != nil {
		f.Fatal(err)
	}
	for _, record := range fixture.Records {
		in, err := hex.DecodeString(record.Input)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(in, record.OutputSize)
	}
	f.Add([]byte{}, -1)
	f.Fuzz(func(t *testing.T, in []byte, outputSize int) {
		before := append([]byte(nil), in...)
		r, status := DecodeRequest(in, outputSize)
		if !bytes.Equal(in, before) {
			t.Fatal("decoder changed input")
		}
		if status != 0 {
			if r != (Request{}) {
				t.Fatal("failed decode leaked partial request")
			}
			return
		}
		if outputSize < 16 || len(in) < 16 {
			t.Fatal("accepted missing command header")
		}
		if r.ContextSize < 0 || r.ContextSize > len(r.Context) {
			t.Fatal("invalid context bounds")
		}
		if r.ContextSize != len(in)-16 {
			t.Fatal("lost request bytes")
		}
		if !bytes.Equal(r.Context[:r.ContextSize], in[16:]) {
			t.Fatal("corrupted context")
		}
		// Decoded storage must be independent of subsequent transport-buffer reuse.
		saved := r
		clear(in)
		if r != saved {
			t.Fatal("decoded request aliases input")
		}
	})
}

func TestPublicFlexIOCommandCaptures(t *testing.T) {
	data, err := os.ReadFile("testdata/flexio-26.01.3154.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Records []struct {
			Input      string
			OutputSize int `json:"output_size"`
		}
	}
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	if len(fixture.Records) != 5 {
		t.Fatal("missing reference captures")
	}
	for i, f := range fixture.Records {
		in, err := hex.DecodeString(f.Input)
		if err != nil {
			t.Fatal(err)
		}
		r, status := DecodeRequest(in, f.OutputSize)
		if status != 0 {
			t.Fatalf("capture%d: status%x", i, status)
		}
		kind := MemoryObject
		if i == 2 || i == 4 {
			kind = ProcessObject
		}
		if r.Kind != kind || r.UID != 0 {
			t.Fatal(i, r)
		}
		if i < 3 {
			if r.Opcode != CreateObject || r.ID != 0 || r.ContextSize != len(in)-16 {
				t.Fatal(i, r)
			}
			in[16] ^= 255
			if r.Context[0] == in[16] {
				t.Fatal("retained caller buffer")
			}
			in[16] ^= 255
		} else if r.Opcode != QueryObject || r.ID != 0x123456 || r.ContextSize != 0 {
			t.Fatal(i, r)
		}
		for n := 0; n < len(in); n++ {
			if got, status := DecodeRequest(in[:n], f.OutputSize); status == 0 || got != (Request{}) {
				t.Fatal("accepted truncation", i, n)
			}
		}
		if _, status := DecodeRequest(in, f.OutputSize-1); status != 0x51 {
			t.Fatal("short output", i, status)
		}
		for _, offset := range []int{4, 5, 12, 13, 14, 15} {
			bad := append([]byte(nil), in...)
			bad[offset] = 1
			if got, status := DecodeRequest(bad, f.OutputSize); status != 3 || got != (Request{}) {
				t.Fatal("reserved header", offset, status)
			}
		}
	}
}

func TestCommandDispatchBoundaries(t *testing.T) {
	in := make([]byte, 16)
	in[0], in[1], in[3], in[7], in[11] = 10, 3, 7, 0x2a, 1
	r, status := DecodeRequest(in, 16)
	if status != 0 || r.UID != 7 || r.ID != 1 || r.Opcode != DestroyObject {
		t.Fatal(r, status)
	}
	in[1] = 1
	if _, status := DecodeRequest(in, 272); status != 2 {
		t.Fatal("accepted MODIFY", status)
	}
	in[1], in[7] = 2, 0x4d
	if _, status := DecodeRequest(in, 272); status != 2 {
		t.Fatal("accepted PCC object", status)
	}
	in = make([]byte, 80)
	in[0], in[7], in[11] = 10, 0x28, 1
	if _, status := DecodeRequest(in, 16); status != 3 {
		t.Fatal("accepted create ID", status)
	}
}
