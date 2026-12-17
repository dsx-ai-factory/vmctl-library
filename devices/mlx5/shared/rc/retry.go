// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package rc

import "time"

// AdaptiveRetry is a bounded software default for ROCE_ACCL adaptive retry.
// Loss doubles the interval, forward ACK progress halves it. The 10ms floor
// follows the model's polling resolution; these are not vendor firmware timing
// constants. Advanced profiles and QP-programmed timeout budgets are unsupported.
// A separate progress deadline prevents ACK-free backoff from extending lifetime.
type AdaptiveRetry struct {
	interval       time.Duration
	last, progress time.Time
}

const RetryFloor = 10 * time.Millisecond
const RetryCeiling = 100 * time.Millisecond
const RetryBudget = 800 * time.Millisecond

func (r *AdaptiveRetry) Interval() time.Duration {
	if r.interval == 0 {
		return RetryFloor
	}
	return r.interval
}

// Start is called only after a frame has actually entered the packet link.
func (r *AdaptiveRetry) Start(now time.Time) {
	if r.last.IsZero() {
		r.last, r.progress = now, now
	}
}

// NewFlight starts a fresh progress budget when outstanding packets go from
// zero to nonzero. Retired ACKs may still be waiting for CQ space.
func (r *AdaptiveRetry) NewFlight(now time.Time) { r.last, r.progress = now, now }

func (r *AdaptiveRetry) Progress(now time.Time) {
	r.interval = max(RetryFloor, r.Interval()/2)
	r.last, r.progress = now, now
}

// Poll returns an action only while packets are outstanding. The owner must not
// call it for CQ backpressure or a locally blocked, never-transmitted WQE.
func (r *AdaptiveRetry) Poll(now time.Time) (retry, exhausted bool) {
	if r.last.IsZero() {
		return false, false
	}
	if now.Sub(r.progress) >= RetryBudget {
		return false, true
	}
	if now.Sub(r.last) < r.Interval() {
		return false, false
	}
	r.last = now
	r.interval = min(RetryCeiling, r.Interval()*2)
	return true, false
}
