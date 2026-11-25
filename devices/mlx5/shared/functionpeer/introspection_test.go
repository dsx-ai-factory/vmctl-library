//go:build !connectx9

// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: MIT
//
package functionpeer

import (
	"bytes"
	"errors"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/introspection"
	"github.com/NVIDIA/vmctl/pkg/device"
	"testing"
)

func TestIntrospectionPairedHostOnly(t *testing.T) {
	h, e, hp, _ := packetPair(t)
	reads := 0
	h.EnableIntrospection(func(a uint64, b []byte) error {
		reads++
		for i := range b {
			b[i] = byte(a + uint64(i))
		}
		return nil
	})
	e.EnableIntrospection(nil)
	dst := make([]byte, 20000)
	if err := e.ReadIntrospection(21, dst); !errors.Is(err, introspection.ErrPending) {
		t.Fatal(err)
	}
	// A foreign native endpoint cannot trigger the host callback.
	poll(t, e)
	if len(hp.incoming) == 0 {
		t.Fatal("no request")
	}
	forged := bytes.Clone(hp.incoming[len(hp.incoming)-1].Data)
	hp.incoming = append([]device.Message{{From: "intruder", Data: forged}}, hp.incoming...)
	for range 10 {
		poll(t, h)
		poll(t, e)
	}
	if err := e.ReadIntrospection(21, dst); err != nil {
		t.Fatal(err)
	}
	if reads != 3 {
		t.Fatalf("reads=%d", reads)
	}
	for i, v := range dst {
		if v != byte(21+i) {
			t.Fatal("data mismatch")
		}
	}
	e.SetEnabled(false)
	poll(t, e)
	poll(t, h)
	if e.IntrospectionReady() {
		t.Fatal("revoked channel ready")
	}
	if err := e.ReadIntrospection(21, dst); !errors.Is(err, introspection.ErrUnavailable) {
		t.Fatal(err)
	}
}
