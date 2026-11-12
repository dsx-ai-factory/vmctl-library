// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package profiling

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"time"
)

type stateRequest struct {
	ctx   context.Context
	limit int
	reply chan any
}

// StateReader transfers snapshot work to the serialized device event loop.
// Construct and bind before exposing it to HTTP requests.
type StateReader struct {
	requests chan stateRequest
	snapshot func(int) any
	notify   func()
}

func NewStateReader(snapshot func(int) any) *StateReader {
	return &StateReader{requests: make(chan stateRequest, 1), snapshot: snapshot}
}
func (s *StateReader) SetNotify(notify func()) {
	if s != nil {
		s.notify = notify
	}
}

// Poll handles at most one request per device event. No HTTP I/O runs here.
func (s *StateReader) Poll() {
	if s == nil {
		return
	}
	select {
	case r := <-s.requests:
		if r.ctx.Err() == nil {
			r.reply <- s.snapshot(r.limit)
		}
	default:
	}
}
func (s *StateReader) read(ctx context.Context, limit int) (any, error) {
	r := stateRequest{ctx, limit, make(chan any, 1)}
	select {
	case s.requests <- r:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	s.notify()
	select {
	case result := <-r.reply:
		return result, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
func (l *Lease) ObserveState(reader *StateReader) {
	if l == nil || reader == nil {
		return
	}
	l.server.statsMu.Lock()
	defer l.server.statsMu.Unlock()
	if l.server.states == nil {
		l.server.states = make(map[*Lease]*StateReader)
	}
	l.server.states[l] = reader
}
func (s *server) serveState(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseUint(r.URL.Query().Get("id"), 10, 64)
	if err != nil {
		http.Error(w, "id must identify an attachment from /debug/mlx5/stats", 400)
		return
	}
	limit := 256
	if value := r.URL.Query().Get("limit"); value != "" {
		limit, err = strconv.Atoi(value)
	}
	if err != nil || limit < 1 || limit > 2048 {
		http.Error(w, "limit must be between 1 and 2048", 400)
		return
	}
	var reader *StateReader
	s.statsMu.Lock()
	for lease, entry := range s.statistics {
		if entry.ID == id {
			reader = s.states[lease]
			break
		}
	}
	s.statsMu.Unlock()
	if reader == nil {
		http.Error(w, "attachment has no state reader", 404)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	state, err := reader.read(ctx, limit)
	if err != nil {
		http.Error(w, "device state snapshot timed out", http.StatusGatewayTimeout)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(state)
}
