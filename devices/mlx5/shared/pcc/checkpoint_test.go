// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package pcc

import (
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/roce"
	"reflect"
	"testing"
	"time"
)

func checkpointProbe(t *testing.T) roce.Packet {
	t.Helper()
	p, err := Request(roce.Packet{SourceMAC: [6]byte{2, 0, 0, 0, 0, 1}, DestinationMAC: [6]byte{2, 0, 0, 0, 0, 2}, SourceIP: [4]byte{192, 0, 2, 1}, DestinationIP: [4]byte{192, 0, 2, 2}}, dpa.PCCProbeID{Owner: 1, Process: 2, Sequence: 3})
	if err != nil {
		t.Fatal(err)
	}
	return p
}
func TestCheckpointResponderRebasesLifetimeAndOwnsPackets(t *testing.T) {
	now := time.Now()
	r, err := NewResponder(2, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	p := checkpointProbe(t)
	if err := r.Enqueue(p, now.Add(-time.Millisecond), 123); err != nil {
		t.Fatal(err)
	}
	state, err := r.Checkpoint(now)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := RestoreResponder(state)
	if err != nil {
		t.Fatal(err)
	}
	clear(state.Queue[0].Packet.Payload)
	for _, candidate := range []*Responder{r, restored} {
		candidate.RebaseCheckpointClock(now, now.Add(time.Hour))
		if candidate.queue[0].arrival == candidate.queue[0].arrival.Round(0) {
			t.Fatal("restored reply clock has no monotonic origin")
		}
		n, err := candidate.Transmit(now.Add(time.Hour), 456, func(frame []byte) bool {
			reply, err := roce.Decode(frame)
			if err != nil {
				t.Fatal(err)
			}
			rx, tx, err := Match(p, reply)
			if err != nil || rx != 123 || tx != 456 {
				t.Fatal("reply data or timestamps changed", rx, tx, err)
			}
			return true
		})
		if err != nil || n != 1 || candidate.Pending() != 0 {
			t.Fatal("reply expired while frozen or was lost", n, err)
		}
	}
}
func TestCheckpointResponderRejectsCorruptState(t *testing.T) {
	now := time.Now()
	r, err := NewResponder(1, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Enqueue(checkpointProbe(t), now, 1); err != nil {
		t.Fatal(err)
	}
	state, err := r.Checkpoint(now)
	if err != nil {
		t.Fatal(err)
	}
	state.Limit = 2
	state.Queue = append(state.Queue, state.Queue[0])
	if _, err := RestoreResponder(state); err == nil {
		t.Fatal("duplicate reply accepted")
	}
	state.Queue = state.Queue[:1]
	state.Queue[0].Arrival = time.Time{}
	if _, err := RestoreResponder(state); err == nil {
		t.Fatal("zero arrival accepted")
	}
	state.Queue[0].Arrival = now
	state.Queue[0].Packet.Payload[8] = 0
	if _, err := RestoreResponder(state); err == nil {
		t.Fatal("corrupt probe accepted")
	}
	r.queue[0].key.port++
	if _, err := r.Checkpoint(now); err == nil {
		t.Fatal("source key mismatch accepted")
	}
}
func TestCheckpointResponderFieldDecisions(t *testing.T) {
	cases := []struct {
		value  any
		fields []string
	}{{Responder{}, []string{"limit", "timeout", "queue"}}, {pendingReply{}, []string{"key", "packet", "arrival", "timestamp"}}, {replyKey{}, []string{"id", "mac", "ip", "port"}}}
	for _, tc := range cases {
		typ := reflect.TypeOf(tc.value)
		if typ.NumField() != len(tc.fields) {
			t.Fatalf("%s needs checkpoint field review", typ)
		}
		for i, name := range tc.fields {
			if typ.Field(i).Name != name {
				t.Fatalf("%s field %d needs checkpoint review", typ, i)
			}
		}
	}
}
