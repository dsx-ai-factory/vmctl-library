// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package rc

import (
	"fmt"
	"maps"
	"time"
)

// Checkpoints carry policy values, never callbacks or host timer handles.
// Rebase excludes the frozen interval from retry budgets and pacing debt.
type RetryCheckpoint struct {
	Interval       time.Duration
	Last, Progress time.Time
}

func (r AdaptiveRetry) Checkpoint(at time.Time) RetryCheckpoint {
	return RetryCheckpoint{r.interval, rebase(r.last, at, at), rebase(r.progress, at, at)}
}
func RestoreRetry(s RetryCheckpoint) (AdaptiveRetry, error) {
	if s.Interval != 0 && (s.Interval < RetryFloor || s.Interval > RetryCeiling) || s.Last.IsZero() != s.Progress.IsZero() || s.Progress.After(s.Last) {
		return AdaptiveRetry{}, fmt.Errorf("invalid RC retry checkpoint")
	}
	return AdaptiveRetry{s.Interval, s.Last, s.Progress}, nil
}
func (r *AdaptiveRetry) Rebase(from, to time.Time) {
	r.last = rebase(r.last, from, to)
	r.progress = rebase(r.progress, from, to)
}

type TransmitCheckpoint struct{ Limit, Credit int }

func (w TransmitWindow) Checkpoint() TransmitCheckpoint { return TransmitCheckpoint{w.limit, w.credit} }
func RestoreTransmit(s TransmitCheckpoint) (TransmitWindow, error) {
	if s.Limit < 0 || s.Limit > WindowSize || s.Credit < 0 || s.Credit >= max(1, s.Limit) {
		return TransmitWindow{}, fmt.Errorf("invalid RC transmit window checkpoint")
	}
	return TransmitWindow{s.Limit, s.Credit}, nil
}

type PacerCheckpoint struct {
	LineBPS    uint64
	Reciprocal uint32
	Next       time.Time
}

func (p *Pacer) Checkpoint(at time.Time) *PacerCheckpoint {
	if p == nil {
		return nil
	}
	return &PacerCheckpoint{p.lineBPS, p.reciprocal, rebase(p.next, at, at)}
}
func RestorePacer(s *PacerCheckpoint) (*Pacer, error) {
	if s == nil {
		return nil, nil
	}
	p, err := NewPacer(s.LineBPS)
	if err != nil {
		return nil, err
	}
	if s.Reciprocal < 4096 {
		return nil, ErrPacingRate
	}
	if err := p.SetReciprocal(s.Reciprocal); err != nil {
		return nil, err
	}
	p.next = s.Next
	return p, nil
}
func (p *Pacer) Rebase(from, to time.Time) {
	if p != nil {
		p.next = rebase(p.next, from, to)
	}
}

type WindowCheckpoint[T any] struct {
	Next    uint32
	Pending map[uint32]T
}

func (w Window[T]) Checkpoint() WindowCheckpoint[T] {
	return WindowCheckpoint[T]{w.Next, maps.Clone(w.pending)}
}
func RestoreWindow[T any](s WindowCheckpoint[T]) (Window[T], error) {
	if s.Next > Mask || len(s.Pending) > WindowSize {
		return Window[T]{}, fmt.Errorf("invalid RC receive window checkpoint")
	}
	for psn := range s.Pending {
		if psn > Mask || Distance(psn, s.Next) >= WindowSize {
			return Window[T]{}, fmt.Errorf("invalid RC buffered PSN %d", psn)
		}
	}
	return Window[T]{s.Next, maps.Clone(s.Pending)}, nil
}
func rebase(t, from, to time.Time) time.Time {
	if t.IsZero() {
		return t
	}
	return to.Add(t.Sub(from))
}
