// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

// Package checkpointgraph joins reviewed, generated codecs without importing
// their owning packages. No reflection-based state serialization is performed.
package checkpointgraph

import (
	"encoding/json"
	"time"
)

// Encoder assigns typed pointer identities before visiting children, preserving
// aliases and cycles across process memory, queues and adapter backends.
// The caller must quiesce the owning execution domain before encoding.
type Encoder interface {
	SaveNode(kind string, pointer any, encode func() (json.RawMessage, error)) (int, error)
	SaveCapability(kind string, value any) (int, error)
	TimeBase() time.Time
	DiscardNetworkTraffic() bool
}

// Decoder publishes only detached placeholders. Adapters bind capabilities and
// validate the complete graph before committing it to a live execution domain.
type Decoder interface {
	LoadNode(kind string, id int, placeholder any, decode func(json.RawMessage) error) (any, error)
	LoadCapability(kind string, id int) (any, error)
}

// Timestamp retains elapsed monotonic time relative to the capture origin when
// encoding/json subsequently drops process-local monotonic clock metadata.
func Timestamp(value, origin time.Time) time.Time {
	if value.IsZero() {
		return value
	}
	return origin.Add(value.Sub(origin))
}
func Rebase(value, from, to time.Time) time.Time {
	if value.IsZero() {
		return value
	}
	return to.Add(value.Sub(from))
}
