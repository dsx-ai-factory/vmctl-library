// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: MIT

// Package checkpointgraph joins reviewed, generated codecs without importing
// their owning packages. No reflection-based state serialization is performed.
package checkpointgraph

import (
	"encoding/json"
	"time"
)

// Encoder is a short-lived capture builder. Pointer identities preserve aliases
// and cycles while the caller quiesces execution. Its callbacks return reviewed
// plain data; no live pointers or callbacks survive into captured state.
type Encoder interface {
	SaveDataNode(kind string, pointer any, capture func() (any, error)) (int, error)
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
