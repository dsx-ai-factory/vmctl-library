// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package rc

// TransmitWindow is a bounded software burst-control policy, not a reproduction
// of proprietary NIC firmware. Loss halves the new-packet allowance; one window
// of newly acknowledged packets adds one slot. Existing in-flight packets stay
// eligible for retransmission even after the allowance shrinks below them.
// The zero value starts at the sequencing ceiling, without slow start.
type TransmitWindow struct{ limit, credit int }

func (w *TransmitWindow) Limit() int {
	if w.limit == 0 {
		return WindowSize
	}
	return w.limit
}
func (w *TransmitWindow) Loss() { w.limit = max(1, w.Limit()/2); w.credit = 0 }

// Progress must count only newly acknowledged, actually emitted packets from
// an authenticated peer. Duplicate, future and negative ACKs contribute zero.
func (w *TransmitWindow) Progress(packets int) {
	if packets <= 0 {
		return
	}
	n := w.Limit()
	if n == WindowSize {
		w.credit = 0
		return
	}
	w.credit += packets
	for w.credit >= n && n < WindowSize {
		w.credit -= n
		n++
	}
	w.limit = n
	if n == WindowSize {
		w.credit = 0
	}
}
