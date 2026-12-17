// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/json"
	"fmt"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/checkpointjson"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/rc"
	"reflect"
	"time"
)

func (g *checkpointEncoder) DiscardNetworkTraffic() bool { return g.configurationOnly }
func (g *checkpointEncoder) TimeBase() time.Time         { return g.now }
func (g *checkpointEncoder) SaveNode(kind string, pointer any, encode func() (json.RawMessage, error)) (int, error) {
	if id, ok := g.ids[pointer]; ok {
		return id, nil
	}
	if len(g.nodes) >= checkpointGraphNodeLimit {
		return 0, fmt.Errorf("checkpoint graph exceeds %d nodes", checkpointGraphNodeLimit)
	}
	id := len(g.nodes) + 1
	g.ids[pointer] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: kind})
	data, err := encode()
	if err != nil {
		return 0, err
	}
	if err := g.recordNode(id, data); err != nil {
		return 0, err
	}
	return id, nil
}
func (g *checkpointDecoder) LoadNode(kind string, id int, placeholder any, decode func(json.RawMessage) error) (any, error) {
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != kind {
		return nil, fmt.Errorf("invalid %s checkpoint reference %d", kind, id)
	}
	if value, ok := g.values[id]; ok {
		if reflect.TypeOf(value) != reflect.TypeOf(placeholder) {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return value, nil
	}
	g.values[id] = placeholder
	if err := decode(g.nodes[id-1].Data); err != nil {
		return nil, err
	}
	return placeholder, nil
}
func (g *checkpointEncoder) SaveCapability(kind string, value any) (int, error) {
	if value == nil {
		return 0, nil
	}
	switch kind {
	case "dpa.Outbox":
		if v, ok := value.(*dpaSendOutbox); ok {
			return savedpaSendOutbox(g, v)
		}
	case "dpa.HostWindow":
		if v, ok := value.(*dpaHostWindow); ok {
			return savedpaHostWindow(g, v)
		}
	}
	return 0, fmt.Errorf("unsupported checkpoint capability %s of type %T", kind, value)
}
func (g *checkpointDecoder) LoadCapability(kind string, id int) (any, error) {
	if id == 0 {
		return nil, nil
	}
	switch kind {
	case "dpa.Outbox":
		return loaddpaSendOutbox(g, id)
	case "dpa.HostWindow":
		return loaddpaHostWindow(g, id)
	}
	return nil, fmt.Errorf("unsupported checkpoint capability %s", kind)
}
func saveCheckpointPacer(g *checkpointEncoder, p *rc.Pacer) (int, error) {
	if p == nil {
		return 0, nil
	}
	return g.SaveNode("rc.Pacer", p, func() (json.RawMessage, error) {
		state := p.Checkpoint(g.now)
		if g.configurationOnly {
			state.Next = time.Time{}
		}
		return json.Marshal(state)
	})
}
func loadCheckpointPacer(g *checkpointDecoder, id int) (*rc.Pacer, error) {
	if id == 0 {
		return nil, nil
	}
	p := new(rc.Pacer)
	value, err := g.LoadNode("rc.Pacer", id, p, func(data json.RawMessage) error {
		var state rc.PacerCheckpoint
		if err := decodeCheckpointJSON(data, &state); err != nil {
			return err
		}
		restored, err := rc.RestorePacer(&state)
		if err != nil {
			return err
		}
		*p = *restored
		return nil
	})
	if err != nil {
		return nil, err
	}
	return value.(*rc.Pacer), nil
}

// Bound graph payloads during traversal as well as the complete envelope.
func (g *checkpointEncoder) recordNode(id int, data json.RawMessage) error {
	if len(data) > checkpointjson.ExpandedLimit-g.bytes {
		return fmt.Errorf("checkpoint graph exceeds %d bytes", checkpointjson.ExpandedLimit)
	}
	g.bytes += len(data)
	g.nodes[id-1].Data = data
	return nil
}
