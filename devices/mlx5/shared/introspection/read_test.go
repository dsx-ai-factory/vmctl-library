// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package introspection

import (
	"bytes"
	"errors"
	"testing"
	"time"
)

func TestCancelReadRejectsLateResponse(t *testing.T) {
	manager := &Channel{Manager: true}
	manager.Bind(9)
	dst := []byte{0xcc}
	if err := manager.Read(16, dst); !errors.Is(err, ErrPending) {
		t.Fatal(err)
	}
	manager.Poll(func([]byte) bool { return true })
	old := append(frame(2, 9, manager.sequence, 16, 1), 0x11)
	manager.CancelRead()
	if manager.CheckpointReady() != nil || !manager.Ready() {
		t.Fatal("cancel retained pending work or revoked the session")
	}
	if err := manager.Read(16, dst); !errors.Is(err, ErrPending) {
		t.Fatal(err)
	}
	manager.Poll(func([]byte) bool { return true })
	manager.Receive(old)
	if manager.received != 0 || dst[0] != 0xcc {
		t.Fatal("cancelled response reached replacement read")
	}
	manager.Receive(append(frame(2, 9, manager.sequence, 16, 1), 0x22))
	if err := manager.Read(16, dst); err != nil || dst[0] != 0x22 {
		t.Fatalf("replacement read: %x, %v", dst, err)
	}
}

func TestReadChunksAndRevocation(t *testing.T) {
	reads := 0
	host := &Channel{ReadMemory: func(a uint64, b []byte) error {
		reads++
		for i := range b {
			b[i] = byte(a + uint64(i))
		}
		return nil
	}}
	dpu := &Channel{Manager: true}
	host.Bind(9)
	dpu.Bind(9)
	dst := bytes.Repeat([]byte{0xcc}, Chunk*2+17)
	if err := dpu.Read(19, dst); !errors.Is(err, ErrPending) {
		t.Fatal(err)
	}
	if err := dpu.CheckpointReady(); !errors.Is(err, ErrPending) {
		t.Fatal("in-flight read checkpointable", err)
	}
	for i := 0; i < 3; i++ {
		// Backpressure must neither discard the request nor touch the destination.
		dpu.Poll(func(b []byte) bool { return false })
		if !bytes.Equal(dst, bytes.Repeat([]byte{0xcc}, len(dst))) {
			t.Fatal("partial destination write")
		}
		var request, response []byte
		dpu.Poll(func(b []byte) bool { request = bytes.Clone(b); return true })
		host.Receive(request)
		host.Poll(func(b []byte) bool { response = bytes.Clone(b); return true })
		dpu.Receive(response)
	}
	if err := dpu.Read(19, dst); err != nil {
		t.Fatal(err)
	}
	for i, v := range dst {
		if v != byte(19+i) {
			t.Fatal("wrong read", i)
		}
	}
	if reads != 3 {
		t.Fatal("duplicate read", reads)
	}
	if err := dpu.CheckpointReady(); err != nil {
		t.Fatal(err)
	}
	if err := dpu.Read(100, dst); !errors.Is(err, ErrPending) {
		t.Fatal(err)
	}
	dpu.Bind(0)
	if err := dpu.Read(100, dst); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
}
func TestRejectMalformedAndFailedRead(t *testing.T) {
	reads := 0
	host := &Channel{ReadMemory: func(a uint64, b []byte) error { reads++; b[0] = 1; return errors.New("denied") }}
	host.Bind(9)
	for _, b := range [][]byte{frame(1, 8, 1, 0, 1), frame(1, 9, 0, 0, 1), frame(1, 9, 1, ^uint64(0), 2), frame(1, 9, 1, 0, Chunk+1), frame(2, 9, 1, 0, 1), append(frame(1, 9, 1, 0, 1), 0)} {
		host.Receive(b)
	}
	if reads != 0 {
		t.Fatal("invalid request reached DMA")
	}
	dpu := &Channel{Manager: true}
	dpu.Bind(9)
	dst := []byte{77}
	if err := dpu.Read(1, dst); !errors.Is(err, ErrPending) {
		t.Fatal(err)
	}
	var request, response []byte
	dpu.Poll(func(b []byte) bool { request = bytes.Clone(b); return true })
	host.Receive(request)
	host.Poll(func(b []byte) bool { response = bytes.Clone(b); return true })
	dpu.Receive(response)
	if err := dpu.Read(1, dst); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
	if dst[0] != 77 || len(response) != header {
		t.Fatal("failed DMA leaked partial data")
	}
}

func TestCancelledReplacementSurvivesBusyHost(t *testing.T) {
	now := time.Unix(100, 0)
	manager := &Channel{Manager: true, now: func() time.Time { return now }}
	reads := 0
	host := &Channel{ReadMemory: func(_ uint64, dst []byte) error { reads++; dst[0] = byte(reads); return nil }}
	manager.Bind(9)
	host.Bind(9)
	dst := []byte{0xcc}
	if err := manager.Read(16, dst); !errors.Is(err, ErrPending) {
		t.Fatal(err)
	}
	var old []byte
	manager.Poll(func(b []byte) bool { old = bytes.Clone(b); return true })
	manager.CancelRead()
	if err := manager.Read(16, dst); !errors.Is(err, ErrPending) {
		t.Fatal(err)
	}
	host.Receive(old)
	manager.Poll(func(b []byte) bool { host.Receive(b); return true }) // Host still has old response queued.
	host.Poll(func(b []byte) bool { manager.Receive(b); return true })
	if manager.received != 0 || dst[0] != 0xcc {
		t.Fatal("old response completed replacement")
	}
	now = now.Add(retryInterval)
	manager.Poll(func(b []byte) bool { host.Receive(b); return true })
	host.Poll(func(b []byte) bool { manager.Receive(b); return true })
	if err := manager.Read(16, dst); err != nil || dst[0] != 2 {
		t.Fatalf("replacement stalled: %x %v", dst, err)
	}
}

func TestReadDroppedFramesRetryAndDeadline(t *testing.T) {
	for _, drop := range []string{"request", "response", "all", "backpressure"} {
		t.Run(drop, func(t *testing.T) {
			now := time.Unix(100, 0)
			manager := &Channel{Manager: true, now: func() time.Time { return now }}
			host := &Channel{ReadMemory: func(_ uint64, dst []byte) error {
				for i := range dst {
					dst[i] = 0x42
				}
				return nil
			}}
			manager.Bind(9)
			host.Bind(9)
			dst := bytes.Repeat([]byte{0xcc}, Chunk+1)
			if err := manager.Read(16, dst); !errors.Is(err, ErrPending) {
				t.Fatal(err)
			}
			manager.Poll(func(b []byte) bool {
				if drop != "request" && drop != "all" && drop != "backpressure" {
					host.Receive(b)
				}
				return drop != "backpressure"
			})
			host.Poll(func(b []byte) bool {
				if drop != "response" {
					manager.Receive(b)
				}
				return true
			})
			if drop == "all" || drop == "backpressure" {
				now = now.Add(readTimeout)
				manager.Poll(func([]byte) bool { t.Fatal("sent after deadline"); return true })
				manager.Receive(append(frame(2, 9, manager.sequence, 16, Chunk), make([]byte, Chunk)...))
				if err := manager.CheckpointReady(); err != nil {
					t.Fatal("deadline blocked checkpoint", err)
				}
				if err := manager.Read(16, dst); !errors.Is(err, ErrUnavailable) {
					t.Fatal("deadline did not fail read", err)
				}
				if !bytes.Equal(dst, bytes.Repeat([]byte{0xcc}, len(dst))) {
					t.Fatal("failed read wrote partial data")
				}
				return
			}
			for range 3 {
				now = now.Add(retryInterval)
				manager.Poll(func(b []byte) bool { host.Receive(b); return true })
				host.Poll(func(b []byte) bool { manager.Receive(b); return true })
			}
			if err := manager.Read(16, dst); err != nil || !bytes.Equal(dst, bytes.Repeat([]byte{0x42}, len(dst))) {
				t.Fatal("lost frame not recovered", err)
			}
			if err := manager.CheckpointReady(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestHostResponseBackpressureExpires(t *testing.T) {
	now := time.Unix(100, 0)
	host := &Channel{now: func() time.Time { return now }, ReadMemory: func(uint64, []byte) error { return nil }}
	host.Bind(9)
	host.Receive(frame(1, 9, 1, 16, 1))
	host.Poll(func([]byte) bool { return false })
	if !errors.Is(host.CheckpointReady(), ErrPending) {
		t.Fatal("pending response lost before deadline")
	}
	now = now.Add(readTimeout)
	if err := host.CheckpointReady(); err != nil {
		t.Fatal("expired response blocked checkpoint", err)
	}
	host.Poll(func([]byte) bool { t.Fatal("expired host response sent"); return true })
	host.Receive(frame(1, 9, 2, 16, 1))
	sent := false
	host.Poll(func([]byte) bool { sent = true; return true })
	if !sent {
		t.Fatal("response expiry revoked usable session")
	}
}
