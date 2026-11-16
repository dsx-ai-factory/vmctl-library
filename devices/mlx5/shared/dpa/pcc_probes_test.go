// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import (
	"reflect"
	"testing"
	"time"
)

func TestPCCProbeRetryWithoutAnotherPacket(t *testing.T) {
	p, err := NewPCCProbes(7, 9, 4, time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(100, 0)
	ids := make([]PCCProbeID, 4)
	want := make(map[uint64]PCCProbeResult)
	for i := range ids {
		ids[i], err = p.Reserve(uint64(i+1), now)
		if err != nil {
			t.Fatal(err)
		}
		if i == 3 {
			continue
		} // Queued, never transmitted.
		if err := p.MarkSent(ids[i], now, 0xfffffff0); err != nil {
			t.Fatal(err)
		}
		if i == 2 {
			continue
		} // Transmitted, no response.
		if err := p.Complete(ids[i], now.Add(100*time.Nanosecond), 84, 8, 16, func(r PCCProbeResult) error {
			want[r.Flow] = r
			return ErrBusy
		}); err != ErrBusy {
			t.Fatal(err)
		}
	}
	if err := p.Retry(nil); err != ErrRange {
		t.Fatal(err)
	}
	var calls []uint64
	if err := p.Retry(func(r PCCProbeResult) error {
		calls = append(calls, r.Flow)
		if r != want[r.Flow] {
			t.Fatal("measurement changed", r)
		}
		if r.Flow == 1 {
			return ErrBusy
		}
		return nil
	}); err != ErrBusy {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(calls, []uint64{1, 2}) || p.Pending() != 3 {
		t.Fatal("blocked queue prevented independent progress", calls, p.Pending())
	}
	p.Expire(now.Add(time.Second))
	if p.Pending() != 1 {
		t.Fatal("retained result expired or unanswered probes survived")
	}
	calls = nil
	if err := p.Retry(func(r PCCProbeResult) error {
		calls = append(calls, r.Flow)
		if r != want[r.Flow] {
			t.Fatal("retry changed measurement", r)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(calls, []uint64{1}) || p.Pending() != 0 {
		t.Fatal(calls, p.Pending())
	}
	if err := p.Retry(func(PCCProbeResult) error { t.Fatal("duplicate publication"); return nil }); err != nil {
		t.Fatal(err)
	}
	p.Close()
	if err := p.Retry(func(PCCProbeResult) error { t.Fatal("closed publication"); return nil }); err != ErrClosed {
		t.Fatal(err)
	}
}

func TestPCCProbeCorrelationAndBackpressure(t *testing.T) {
	p, err := NewPCCProbes(7, 9, 1, time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(100, 0)
	id, err := p.Reserve(0x2001, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Reserve(0x2001, now); err != ErrBusy {
		t.Fatal("duplicate flow", err)
	}
	if _, err := p.Reserve(0x2002, now); err != ErrLimit {
		t.Fatal("unbounded probes", err)
	}
	calls := 0
	publish := func(PCCProbeResult) error { calls++; return nil }
	if err := p.Complete(id, now, 1, 2, 3, publish); err != ErrPermission || calls != 0 {
		t.Fatal("unsent response", err, calls)
	}
	if err := p.MarkSent(id, now, 0xfffffff0); err != nil {
		t.Fatal(err)
	}
	if err := p.MarkSent(id, now, 0); err != ErrBusy {
		t.Fatal("send timestamp overwritten", err)
	}
	foreign := id
	foreign.Process++
	if err := p.Complete(foreign, now, 1, 2, 3, publish); err != ErrPermission {
		t.Fatal("foreign response", err)
	}
	var first PCCProbeResult
	if err := p.Complete(id, now.Add(100*time.Nanosecond), 0x54, 0xfffffff8, 0x20, func(r PCCProbeResult) error { first = r; return ErrBusy }); err != ErrBusy {
		t.Fatal(err)
	}
	if first.Sent != 0xfffffff0 || first.Received != 0x54 || first.RemoteReceived != 0xfffffff8 || first.RemoteSent != 0x20 || first.Flow != 0x2001 {
		t.Fatal("measurement altered", first)
	}
	p.Expire(now.Add(time.Second))
	if p.Pending() != 1 {
		t.Fatal("received result lost under backpressure")
	}
	if err := p.Complete(id, now.Add(time.Second), 999, 1, 2, publish); err != ErrPermission {
		t.Fatal("conflicting duplicate", err)
	}
	if err := p.Complete(id, now.Add(time.Second), 999, 0xfffffff8, 0x20, func(r PCCProbeResult) error {
		if r != first {
			t.Fatal("retry changed measurement", r, first)
		}
		calls++
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if p.Pending() != 0 || calls != 1 {
		t.Fatal("publication count", p.Pending(), calls)
	}
	if err := p.Complete(id, now, 0, 0, 0, publish); err != ErrPermission || calls != 1 {
		t.Fatal("replayed response", err, calls)
	}
	next, err := p.Reserve(0x2001, now)
	if err != nil || next == id {
		t.Fatal("correlation reused", next, err)
	}
	p.RemoveFlow(0x2001)
	if err := p.MarkSent(next, now, 0); err != ErrPermission {
		t.Fatal("retired flow accepted", err)
	}
	p.Close()
	if _, err := p.Reserve(1, now); err != ErrClosed {
		t.Fatal(err)
	}
}

func TestPCCProbeExpiryAndBounds(t *testing.T) {
	now := time.Unix(100, 0)
	p, err := NewPCCProbes(1, 1, 1, time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 1000; i++ {
		id, err := p.Reserve(1, now)
		if err != nil {
			t.Fatal(err)
		}
		if i%2 == 0 {
			p.Expire(now.Add(time.Millisecond))
		} else {
			if err := p.MarkSent(id, now.Add(time.Nanosecond), 1); err != nil {
				t.Fatal(err)
			}
			if err := p.Complete(id, now.Add(time.Millisecond+time.Nanosecond), 2, 3, 4, func(PCCProbeResult) error { t.Fatal("expired result published"); return nil }); err != ErrClosed {
				t.Fatal(err)
			}
		}
		if p.Pending() != 0 || len(p.flows) != 0 {
			t.Fatal("expiry leaked capacity")
		}
	}
	id, _ := p.Reserve(2, now)
	if err := p.MarkSent(id, now.Add(-time.Nanosecond), 0); err != ErrRange {
		t.Fatal("negative time", err)
	}
	if err := p.MarkSent(id, now.Add(time.Millisecond), 0); err != ErrClosed {
		t.Fatal("expired queued send", err)
	}
	p.next = ^uint64(0)
	if _, err := p.Reserve(2, now); err != ErrLimit {
		t.Fatal("wrapped correlation identity", err)
	}
}

func TestPCCProbeTransmissionAcceptance(t *testing.T) {
	p, err := NewPCCProbes(3, 4, 4, time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(100, 0)
	ids := make([]PCCProbeID, 3)
	for i := range ids {
		ids[i], err = p.Reserve(uint64(i+1), now)
		if err != nil {
			t.Fatal(err)
		}
	}
	var calls []PCCProbeID
	send := func(id PCCProbeID, flow uint64) bool {
		calls = append(calls, id)
		if id != ids[flow-1] {
			t.Fatal("wrong request identity", id, flow)
		}
		return flow == 2
	}
	if _, err := p.Transmit(now.Add(-time.Nanosecond), 7, send); err != ErrRange || len(calls) != 0 {
		t.Fatal("backward clock transmitted", err)
	}
	if n, err := p.Transmit(now.Add(100*time.Nanosecond), 100, send); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	if !reflect.DeepEqual(calls, ids) {
		t.Fatal("request order", calls)
	}
	if err := p.Complete(ids[0], now.Add(200*time.Nanosecond), 200, 110, 120, func(PCCProbeResult) error { t.Fatal("rejected request completed"); return nil }); err != ErrPermission {
		t.Fatal(err)
	}
	if err := p.Complete(ids[1], now.Add(200*time.Nanosecond), 200, 110, 120, func(r PCCProbeResult) error {
		if r.Sent != 100 || r.Flow != 2 {
			t.Fatal("wrong accepted measurement", r)
		}
		return ErrBusy
	}); err != ErrBusy {
		t.Fatal(err)
	}
	calls = nil
	if n, err := p.Transmit(now.Add(300*time.Nanosecond), 300, func(id PCCProbeID, flow uint64) bool { calls = append(calls, id); return true }); err != nil || n != 2 {
		t.Fatal(n, err)
	}
	if !reflect.DeepEqual(calls, []PCCProbeID{ids[0], ids[2]}) {
		t.Fatal("accepted request retransmitted", calls)
	}
	if err := p.Complete(ids[0], now.Add(400*time.Nanosecond), 400, 310, 320, func(r PCCProbeResult) error {
		if r.Sent != 300 {
			t.Fatal("queued time used as send time", r)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// Expired queued requests must never escape onto the wire.
	_, err = p.Reserve(4, now)
	if err != nil {
		t.Fatal(err)
	}
	if n, err := p.Transmit(now.Add(time.Millisecond), 1000000, func(PCCProbeID, uint64) bool { t.Fatal("expired or already sent request transmitted"); return true }); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	if p.Pending() != 2 {
		t.Fatal("expired queued request leaked", p.Pending())
	}
	p.Close()
	if _, err := p.Transmit(now, 0, send); err != ErrClosed {
		t.Fatal(err)
	}
}
