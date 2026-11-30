// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package pcccontrol

import (
	"bytes"
	"testing"
)

func TestOwnedReplyBackpressureAndReset(t *testing.T) {
	calls := 0
	server := New(true, func(write bool, p []byte) byte {
		calls++
		if !write || p[0] != 7 {
			t.Fatal("request corrupted")
		}
		p[4] = 42
		return 0
	})
	client := New(false, nil)
	server.Connect("second")
	client.Connect("first")
	full := false
	pump := func() {
		for range 3 {
			client.Poll(func(_ string, p []byte) bool {
				if full {
					return false
				}
				return server.Receive("second", p)
			})
			server.Poll(func(_ string, p []byte) bool { return client.Receive("first", p) })
		}
	}
	pump()
	payload := make([]byte, size)
	payload[0] = 7
	if client.Exchange(true, payload) != Pending {
		t.Fatal("early success")
	}
	request := bytes.Clone(client.request)
	full = true
	pump()
	if calls != 0 || client.Exchange(true, payload) != Pending {
		t.Fatal("backpressure lost")
	}
	full = false
	pump()
	reply := bytes.Clone(client.reply)
	if calls != 1 || client.Exchange(true, payload) != 0 || payload[4] != 42 {
		t.Fatal(calls, payload[4])
	}
	// A delayed duplicate does not execute the request twice.
	server.Receive("second", request)
	pump()
	if calls != 1 {
		t.Fatal("duplicate executed")
	}
	payload[4] = 0
	if client.Exchange(true, payload) != Pending {
		t.Fatal("new operation reused old reply")
	}
	client.Receive("stranger", reply)
	client.Receive("first", reply)
	if client.reply != nil {
		t.Fatal("foreign or stale reply accepted")
	}
	server.Reset()
	server.Receive("second", request)
	pump()
	if calls != 1 {
		t.Fatal("old server epoch executed")
	}
	if client.Exchange(true, payload) != Pending {
		t.Fatal("reset completed old request")
	}
	pump()
	if client.Exchange(true, payload) != 0 || calls != 2 {
		t.Fatal("reconnect failed", calls)
	}
	// A client PCI reset obtains a fresh handshake even without a peer disconnect.
	client.Reset()
	pump()
	payload[4] = 0
	if client.Exchange(true, payload) != Pending {
		t.Fatal("client reset failed")
	}
	pump()
	if client.Exchange(true, payload) != 0 || calls != 3 {
		t.Fatal("client reset exchange", calls)
	}
	client.Connect("")
	if client.Exchange(true, payload) != 8 {
		t.Fatal("disconnected authority")
	}
}

func TestMalformedAndUnrelatedMessages(t *testing.T) {
	calls := 0
	s := New(true, func(bool, []byte) byte { calls++; return 0 })
	s.Connect("authorized")
	p := packet(2, s.epoch, 1, make([]byte, size))
	for _, mutate := range []func([]byte){func(p []byte) { p[10] = 1 }, func(p []byte) { p[11] = 1 }, func(p []byte) { p[9] = 2 }, func(p []byte) { p[16] ^= 1 }} {
		b := bytes.Clone(p)
		mutate(b)
		s.Receive("authorized", b)
	}
	for n := 8; n < len(p); n++ {
		s.Receive("authorized", p[:n])
	}
	s.Receive("host", p)
	s.Poll(func(string, []byte) bool { return true })
	if calls != 0 {
		t.Fatal("unauthorized command")
	}
	if s.Receive("authorized", []byte("other protocol")) {
		t.Fatal("stole unrelated packet")
	}
}
