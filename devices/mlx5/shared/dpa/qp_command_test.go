// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"testing"
)

func TestPublicSendQPCreate(t *testing.T) {
	raw, err := os.ReadFile("testdata/flexio-26.01.3154-send-qp.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct{ Input string }
	if err = json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	in, err := hex.DecodeString(fixture.Input)
	if err != nil {
		t.Fatal(err)
	}
	r, status := DecodeSendQPCreate(in, 16)
	if status != 0 || r.PD != 1 || r.UAR != 1 || r.SendCQ != 1 || r.ReceiveCQ != 1 || r.RingMemory != 1 || r.DoorbellMemory != 1 || r.RingOffset != 0x3000 || r.DoorbellOffset != 0x4000 || r.LogSize != 2 {
		t.Fatal(r, status)
	}
	for _, offset := range []int{4, 8, 25, 28, 33, 196, 232, 268, 271} {
		bad := append([]byte(nil), in...)
		bad[offset] ^= 0x80
		if _, status := DecodeSendQPCreate(bad, 16); status == 0 {
			t.Fatal("accepted unsupported field", offset)
		}
	}
	for _, mode := range []byte{0x40, 0x80, 0xc0, 0x81} {
		candidate := append([]byte(nil), in...)
		candidate[40] = mode
		got, status := DecodeSendQPCreate(candidate, 16)
		if mode == 0x80 {
			if status != 0 || got.SendDoorbellMode != 2 {
				t.Fatal(got, status)
			}
		} else if status == 0 {
			t.Fatal("unsupported doorbell mode", mode)
		}
	}
	internal := append([]byte(nil), in...)
	internal[40] = 0x80
	clear(internal[184:192])
	clear(internal[252:256])
	if r, status := DecodeSendQPCreate(internal, 16); status != 0 || r.DoorbellMemory != 0 || r.SendDoorbellMode != 2 {
		t.Fatal(r, status)
	}
	internal[40] = 0
	if _, status := DecodeSendQPCreate(internal, 16); status == 0 {
		t.Fatal("ordinary SEND without DBR")
	}
	if _, s := DecodeSendQPCreate(in[:271], 16); s != 0x50 {
		t.Fatal(s)
	}
	if _, s := DecodeSendQPCreate(in, 15); s != 0x51 {
		t.Fatal(s)
	}
}

func TestPublicReceiveQPCreate(t *testing.T) {
	raw, err := os.ReadFile("testdata/flexio-26.01.3154-receive-qp.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct{ Input string }
	if err = json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	in, err := hex.DecodeString(fixture.Input)
	if err != nil {
		t.Fatal(err)
	}
	r, status := DecodeReceiveQPCreate(in, 16)
	if status != 0 || r.LogSize != 2 || r.RingMemory != 2 || r.DoorbellMemory != 3 || r.PD != 1 || r.UAR != 1 {
		t.Fatal(r, status)
	}
	if _, status := DecodeSendQPCreate(in, 16); status == 0 {
		t.Fatal("receive QP decoded as send")
	}
	for _, offset := range []int{25, 33, 34, 196, 232, 268} {
		bad := append([]byte(nil), in...)
		bad[offset] ^= 0x80
		if _, s := DecodeReceiveQPCreate(bad, 16); s == 0 {
			t.Fatal(offset)
		}
	}
}

func TestPublicDTraceReceiveQP(t *testing.T) {
	raw, err := os.ReadFile("testdata/flexio-26.01.3154-dtrace-receive-qp.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct{ Input string }
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	in, err := hex.DecodeString(fixture.Input)
	if err != nil {
		t.Fatal(err)
	}
	if r, status := DecodeReceiveQPCreate(in, 16); status != 0 || r.LogSize != 7 {
		t.Fatal(r, status)
	}
	for _, transport := range []byte{2, 3, 4, 7, 0x80} {
		in[25] = transport
		if _, status := DecodeReceiveQPCreate(in, 16); status == 0 {
			t.Fatal("unsupported transport", transport)
		}
	}
}
