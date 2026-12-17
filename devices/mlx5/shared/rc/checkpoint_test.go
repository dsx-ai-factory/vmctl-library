// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package rc

import (
	"reflect"
	"testing"
	"time"
)

func TestCheckpointPoliciesAndWindow(t *testing.T) {
	now := time.Now()
	r := AdaptiveRetry{}
	r.Start(now)
	r.Poll(now.Add(RetryFloor))
	restored, err := RestoreRetry(r.Checkpoint(now.Add(RetryFloor)))
	if err != nil {
		t.Fatal(err)
	}
	restored.Rebase(now.Add(RetryFloor), now.Add(time.Hour+RetryFloor))
	retry, exhausted := restored.Poll(now.Add(time.Hour + 3*RetryFloor))
	if !retry || exhausted {
		t.Fatal("retry budget changed")
	}
	w := TransmitWindow{}
	w.Loss()
	w.Progress(3)
	tw, err := RestoreTransmit(w.Checkpoint())
	if err != nil || tw != w {
		t.Fatal("lost transmit credit", err)
	}
	window := Window[uint64]{}
	window.Reset(Mask)
	window.Offer(0, 123)
	rw, err := RestoreWindow(window.Checkpoint())
	if err != nil {
		t.Fatal(err)
	}
	rw.Commit()
	v, ok := rw.Peek()
	if !ok || v != 123 || window.Next != Mask || window.Len() != 1 {
		t.Fatal("window lost wraparound or shared backing")
	}
	rw.Commit()
	if window.Len() != 1 {
		t.Fatal("restored window aliases source")
	}
}
func TestCheckpointRejectsInvalidPolicies(t *testing.T) {
	if _, err := RestoreRetry(RetryCheckpoint{Interval: time.Nanosecond}); err == nil {
		t.Fatal("retry interval")
	}
	if _, err := RestoreTransmit(TransmitCheckpoint{1, 1}); err == nil {
		t.Fatal("transmit credit")
	}
	if _, err := RestorePacer(&PacerCheckpoint{LineBPS: 1, Reciprocal: 0}); err == nil {
		t.Fatal("pacing reciprocal")
	}
	if _, err := RestoreWindow(WindowCheckpoint[int]{Next: 0, Pending: map[uint32]int{WindowSize: 1}}); err == nil {
		t.Fatal("outside receive window")
	}
}

// The model's generated graph audits local fields. Audit these opaque policy
// structs here too, so adding private execution state requires a codec review.
func TestCheckpointPolicyFieldsAreReviewed(t *testing.T) {
	cases := []struct {
		value  any
		fields []string
	}{
		{AdaptiveRetry{}, []string{"interval", "last", "progress"}},
		{TransmitWindow{}, []string{"limit", "credit"}},
		{Pacer{}, []string{"lineBPS", "reciprocal", "next"}},
		{Window[int]{}, []string{"Next", "pending"}},
	}
	for _, tc := range cases {
		typ := reflect.TypeOf(tc.value)
		if typ.NumField() != len(tc.fields) {
			t.Fatalf("%s has unreviewed checkpoint fields", typ)
		}
		for i, name := range tc.fields {
			if typ.Field(i).Name != name {
				t.Fatalf("%s field %d requires checkpoint review", typ, i)
			}
		}
	}
}
