// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
// Package rc supplies bounded RC sequencing mechanisms, independent of device DMA.
package rc

const Mask uint32 = 1<<24 - 1
const Half uint32 = 1 << 23
const WindowSize = 16

func Distance(psn, base uint32) uint32 { return (psn - base) & Mask }

type Admission uint8

const (
	Buffered Admission = iota
	Duplicate
	Outside
)

// Window buffers future packets but retires only its contiguous prefix. The
// owner validates peer identity before Offer and authorizes DMA before Commit.
// Sequence ambiguity requires packet lifetime to remain below half the PSN
// space; no on-wire generation number is invented by this mechanism.
type Window[T any] struct {
	Next    uint32
	pending map[uint32]T
}

func (w *Window[T]) Reset(psn uint32) { w.Next = psn & Mask; w.pending = nil }
func (w *Window[T]) Classify(psn uint32) Admission {
	d := Distance(psn, w.Next)
	if d >= Half {
		if d > Half {
			return Duplicate
		}
		return Outside
	}
	if d >= WindowSize {
		return Outside
	}
	if _, ok := w.pending[psn]; ok {
		return Duplicate
	}
	return Buffered
}
func (w *Window[T]) Offer(psn uint32, value T) Admission {
	result := w.Classify(psn)
	if result != Buffered {
		return result
	}
	if w.pending == nil {
		w.pending = make(map[uint32]T)
	}
	w.pending[psn] = value
	return Buffered
}
func (w *Window[T]) Peek() (T, bool) { v, ok := w.pending[w.Next]; return v, ok }
func (w *Window[T]) Commit()         { delete(w.pending, w.Next); w.Next = (w.Next + 1) & Mask }
func (w *Window[T]) Len() int        { return len(w.pending) }

// Advance accepts only ACKs for packets actually sent in this WQE. Returning
// the old frontier for stale/future ACKs prevents completion across unsent data.
func Advance(start uint32, acked, sent int, psn uint32) int {
	offset := Distance(psn, start)
	if offset < uint32(sent) && offset >= uint32(acked) {
		return int(offset) + 1
	}
	return acked
}
