// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package pcc

import (
	"encoding/hex"
	"testing"
	"time"

	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/roce"
)

func wirePacket(t *testing.T, p roce.Packet) roce.Packet {
	t.Helper()
	b, err := roce.Encode(p)
	if err != nil {
		t.Fatal(err)
	}
	out, err := roce.Decode(b)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestEmulatedProbeRoundTrip(t *testing.T) {
	tracker, err := dpa.NewPCCProbes(7, 9, 2, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(100, 0)
	id, err := tracker.Reserve(0x2001, now)
	if err != nil {
		t.Fatal(err)
	}
	path := roce.Packet{SourceMAC: [6]byte{2, 0, 0, 0, 0, 1}, DestinationMAC: [6]byte{2, 0, 0, 0, 0, 2},
		SourceIP: [4]byte{192, 0, 2, 1}, DestinationIP: [4]byte{192, 0, 2, 2}, DSCP: 10}
	request, err := Request(path, id)
	if err != nil {
		t.Fatal(err)
	}
	// Link rejection cannot start a measurement or emit a response.
	if n, err := tracker.Transmit(now, 100, func(dpa.PCCProbeID, uint64) bool { return false }); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	var remoteRequest roce.Packet
	if n, err := tracker.Transmit(now.Add(time.Microsecond), 0xfffffff0, func(actual dpa.PCCProbeID, flow uint64) bool {
		if actual != id || flow != 0x2001 {
			t.Fatal(actual, flow)
		}
		remoteRequest = wirePacket(t, request)
		return true
	}); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	// Remote clock is independent. A blocked reply rebuilds its send timestamp,
	// preserving its original receive timestamp; no local loopback completion.
	response, err := Response(remoteRequest, 500, 510, 48)
	if err != nil {
		t.Fatal(err)
	}
	response, err = Response(remoteRequest, 500, 550, 48)
	if err != nil {
		t.Fatal(err)
	}
	// Captured independently by executing the unchanged public NP builder
	// with this versioned opaque context (before its user payload callback).
	if got := hex.EncodeToString(response.Payload[:36]); got != "010d018100000000564d5001000700000000000000000009000000000000000100000000" {
		t.Fatal("public NP envelope mismatch", got)
	}
	reply := wirePacket(t, response)
	if got, err := Identity(reply); err != nil || got != id {
		t.Fatal(got, err)
	}
	t2, t3, err := Match(request, reply)
	if err != nil || t2 != 500 || t3 != 550 {
		t.Fatal(t2, t3, err)
	}
	var result dpa.PCCProbeResult
	if err := tracker.Complete(id, now.Add(1100*time.Nanosecond), 84, t2, t3, func(r dpa.PCCProbeResult) error { result = r; return dpa.ErrBusy }); err != dpa.ErrBusy {
		t.Fatal(err)
	}
	if result.Sent != 0xfffffff0 || result.Received != 84 || result.RemoteReceived != 500 || result.RemoteSent != 550 {
		t.Fatal(result)
	}
	if err := tracker.Retry(func(r dpa.PCCProbeResult) error {
		if r != result {
			t.Fatal(r)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := tracker.Complete(id, now.Add(1200*time.Nanosecond), 184, t2, t3, func(dpa.PCCProbeResult) error { t.Fatal("duplicate completed"); return nil }); err != dpa.ErrPermission {
		t.Fatal(err)
	}
	for i := 0; i < 48; i++ {
		bad := reply
		bad.Payload = append([]byte(nil), reply.Payload...)
		bad.Payload[i] ^= 1
		_, _, err := Match(request, bad)
		// Bytes36..43 are measurements: they are opaque to envelope validation.
		if (i < 36 || i >= 44) && err == nil {
			t.Fatal("altered context/version accepted", i)
		}
	}
	bad := reply
	bad.SourceIP[3]++
	if _, _, err := Match(request, bad); err == nil {
		t.Fatal("foreign responder accepted")
	}
	for n := 0; n < 48; n++ {
		bad := remoteRequest
		bad.Payload = bad.Payload[:n]
		if _, err := Response(bad, 0, 0, 0); err == nil {
			t.Fatal("truncated request", n)
		}
	}
}
