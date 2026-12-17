// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package functionpeer

import (
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/functioncontrol"
	"github.com/NVIDIA/vmctl/pkg/device"
	"testing"
)

func TestVportSnapshotsAuthenticateCoalesceAndWithdraw(t *testing.T) {
	h, e, hp, ep := packetPair(t)
	if _, ok := e.RemoteVport(); ok {
		t.Fatal("uninitialized observation published")
	}
	v := functioncontrol.VportSnapshot{Admin: 2, Up: true}
	v.CapsValid = true
	v.CurrentCaps[255] = 7
	v.MaximumCaps[0] = 8
	v.CurrentCaps2[255] = 17
	v.MaximumCaps2[0] = 18
	v.Counters[0] = [4]uint64{1, 0x123456789, 3, 4}
	v.Context[246] = 2
	v.Context[251] = 9
	v.Counts[1] = 1
	v.Lists[1][7] = 0x99
	h.SetLocalVport(v)
	poll(t, h)
	poll(t, e)
	got, ok := e.RemoteVport()
	if !ok || got.Context != v.Context || got.Lists != v.Lists || got.Counts != v.Counts || !got.Up || !got.CapsValid || got.CurrentCaps != v.CurrentCaps || got.MaximumCaps != v.MaximumCaps || got.CurrentCaps2 != v.CurrentCaps2 || got.MaximumCaps2 != v.MaximumCaps2 || got.Counters != v.Counters {
		t.Fatal("missing host observation")
	}
	old := got.Encode()
	hp.full = true
	v.Context[251] = 10
	v.Counters[0][0] = 10
	h.SetLocalVport(v)
	poll(t, h)
	v.Context[251] = 11
	v.Counters[0][0] = 11
	h.SetLocalVport(v)
	poll(t, h)
	got, _ = e.RemoteVport()
	if got.Context[251] != 9 {
		t.Fatal("full transport manufactured update")
	}
	hp.full = false
	poll(t, h)
	poll(t, e)
	got, _ = e.RemoteVport()
	if got.Context[251] != 11 || got.Counters != v.Counters {
		t.Fatal("latest update lost")
	}
	// Manager reset invalidates observations until the new challenge is served.
	e.Reset()
	if _, ok = e.RemoteVport(); ok {
		t.Fatal("reset retained observation")
	}
	for range 4 {
		poll(t, e)
		poll(t, h)
	}
	poll(t, e)
	got, ok = e.RemoteVport()
	if !ok || got.Context[251] != 11 {
		t.Fatal("reset did not republish unchanged state")
	}
	ep.incoming = append(ep.incoming, device.Message{From: "h", Data: old[:]})
	forged := got
	forged.Context[251] = 99
	b := forged.Encode()
	ep.incoming = append(ep.incoming, device.Message{From: "intruder", Data: b[:]})
	poll(t, e)
	got, _ = e.RemoteVport()
	if got.Context[251] != 11 {
		t.Fatal("stale or forged observation accepted")
	}
	// A host reset must wait for the reset model's observation, rather than
	// publish its cached pre-reset context under the new handshake nonce.
	h.Reset()
	for range 4 {
		poll(t, h)
		poll(t, e)
	}
	if _, ok = e.RemoteVport(); ok {
		t.Fatal("host reset republished pre-reset observation")
	}
	v.Up = false
	h.SetLocalVport(v)
	poll(t, h)
	poll(t, e)
	got, ok = e.RemoteVport()
	if !ok || got.Up {
		t.Fatal("reset model observation not published")
	}
	ep.members[0].Connected = false
	poll(t, e)
	if _, ok = e.RemoteVport(); ok {
		t.Fatal("disconnected host still present")
	}
}
