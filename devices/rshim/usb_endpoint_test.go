// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package main

import (
	"context"
	"io"
	"net"
	"path/filepath"
	"testing"
	"time"

	"github.com/NVIDIA/vmctl/devices/rshim/model"
)

func TestUSBEndpointReconnectsToSameSocket(t *testing.T) {
	path := filepath.Join(t.TempDir(), "redir")
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	first, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { defer close(done); serveUSBConnections(ctx, path, first, model.New("reconnect")) }()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Error("USB worker failed to stop")
		}
	})
	for range 2 {
		deadline := time.Now().Add(3 * time.Second)
		if err := listener.SetDeadline(deadline); err != nil {
			t.Fatal(err)
		}
		conn, err := listener.AcceptUnix()
		if err != nil {
			t.Fatal(err)
		}
		func() {
			defer conn.Close()
			if err := conn.SetDeadline(deadline); err != nil {
				t.Fatal(err)
			}
			var header [12]byte
			if err := usbReply(conn, 0, 0, make([]byte, 64)); err != nil {
				t.Fatal(err)
			}
			if _, err := io.ReadFull(conn, header[:]); err != nil {
				t.Fatal(err)
			}
			if le.Uint32(header[:]) != 0 || le.Uint32(header[4:]) < 64 {
				t.Fatalf("unexpected usbredir hello: %x", header)
			}
		}()
	}
}

func TestUSBControllerRetriesUntilClose(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	attempts := 0
	superviseUSBController(ctx, func() error {
		attempts++
		if attempts == 2 {
			cancel()
		}
		return io.EOF
	})
	if attempts != 2 {
		t.Fatalf("controller ran %d times", attempts)
	}
}
