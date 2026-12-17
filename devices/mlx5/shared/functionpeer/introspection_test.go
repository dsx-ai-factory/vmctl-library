//go:build !connectx9

// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package functionpeer

import (
	"bytes"
	"errors"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/introspection"
	"github.com/NVIDIA/vmctl/pkg/device"
	"testing"
)

func TestIntrospectionEnableAndReadSamePoll(t *testing.T) {
	h, e, _, _ := packetPair(t)
	reads := 0
	h.EnableIntrospection(func(_ uint64, dst []byte) error {
		reads++
		copy(dst, "hostdata")
		return nil
	})
	e.EnableIntrospection(nil)
	e.SetEnabled(false)
	poll(t, e)
	poll(t, h)
	e.SetEnabled(true)
	dst := make([]byte, 8)
	if err := e.ReadIntrospection(16, dst); !errors.Is(err, introspection.ErrPending) {
		t.Fatal(err)
	}
	poll(t, e) // Queues enabling State and the read before the host polls.
	for range 4 {
		poll(t, h)
		poll(t, e)
	}
	if err := e.ReadIntrospection(16, dst); err != nil || reads != 1 || string(dst) != "hostdata" {
		t.Fatalf("read after enabling: data %q reads %d error %v", dst, reads, err)
	}
}

func TestIntrospectionDisableAndReadSamePoll(t *testing.T) {
	h, e, hp, _ := packetPair(t)
	reads := 0
	h.EnableIntrospection(func(uint64, []byte) error { reads++; return nil })
	e.EnableIntrospection(nil)
	h.IntrospectionReady() // Establish the old enabled binding.
	if err := e.ReadIntrospection(16, make([]byte, 8)); !errors.Is(err, introspection.ErrPending) {
		t.Fatal(err)
	}
	poll(t, e)
	request := hp.incoming[len(hp.incoming)-1]
	hp.incoming = hp.incoming[:len(hp.incoming)-1]
	e.SetEnabled(false)
	poll(t, e)
	hp.incoming = append(hp.incoming, request) // An old request arrives after disable.
	poll(t, h)
	if reads != 0 || h.IntrospectionReady() {
		t.Fatalf("read dispatched after disable: reads %d", reads)
	}
}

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
