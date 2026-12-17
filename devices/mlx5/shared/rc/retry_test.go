// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package rc

import (
	"testing"
	"time"
)

func TestAdaptiveRetryLossProgressAndDeadline(t *testing.T) {
	var r AdaptiveRetry
	now := time.Unix(1, 0)
	if a, b := r.Poll(now.Add(time.Hour)); a || b {
		t.Fatal("untransmitted work timed out")
	}
	r.Start(now)
	elapsed := time.Duration(0)
	for _, want := range []time.Duration{10, 20, 40, 80, 100, 100} {
		interval := want * time.Millisecond
		if r.Interval() != interval {
			t.Fatal(r.Interval(), interval)
		}
		elapsed += interval
		if a, b := r.Poll(now.Add(elapsed - time.Nanosecond)); a || b {
			t.Fatal("early")
		}
		if a, b := r.Poll(now.Add(elapsed)); !a || b {
			t.Fatal("missing retry")
		}
	}
	r.Progress(now.Add(elapsed))
	if r.Interval() != 50*time.Millisecond {
		t.Fatal("progress decrease")
	}
	if a, b := r.Poll(now.Add(elapsed + RetryBudget)); a || !b {
		t.Fatal("deadline")
	}
}
