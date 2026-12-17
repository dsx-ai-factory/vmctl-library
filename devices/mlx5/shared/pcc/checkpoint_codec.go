// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
// Code generated from reviewed checkpoint field selections; DO NOT EDIT.
package pcc

import (
	"encoding/json"
	"fmt"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/checkpointgraph"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/checkpointjson"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/roce"
)

type CheckpointTransport struct {
	Tracker  int `json:"tracker"`
	Requests []struct {
		Key   dpa.CheckpointPCCProbeID
		Value CheckpointRequest
	} `json:"requests"`
}

func EncodeCheckpointTransport(g checkpointgraph.Encoder, v Transport) (CheckpointTransport, error) {
	var r CheckpointTransport
	var err error
	if g.DiscardNetworkTraffic() {
		v.requests = make(map[dpa.PCCProbeID]request)
	}
	r.Tracker, err = dpa.SaveCheckpointPCCProbes(g, v.tracker)
	if err != nil {
		return r, err
	}
	r.Requests, err = func(v1 map[dpa.PCCProbeID]request) ([]struct {
		Key   dpa.CheckpointPCCProbeID
		Value CheckpointRequest
	}, error) {
		if v1 == nil {
			return nil, nil
		}
		r1 := make([]struct {
			Key   dpa.CheckpointPCCProbeID
			Value CheckpointRequest
		}, 0, len(v1))
		for key, value := range v1 {
			k, err := dpa.EncodeCheckpointPCCProbeID(g, key)
			if err != nil {
				return nil, err
			}
			val, err := EncodeCheckpointRequest(g, value)
			if err != nil {
				return nil, err
			}
			r1 = append(r1, struct {
				Key   dpa.CheckpointPCCProbeID
				Value CheckpointRequest
			}{k, val})
		}
		return r1, nil
	}(v.requests)
	if err != nil {
		return r, err
	}
	return r, nil
}
func DecodeCheckpointTransport(g checkpointgraph.Decoder, v CheckpointTransport) (Transport, error) {
	var r Transport
	var err error
	r.tracker, err = dpa.LoadCheckpointPCCProbes(g, v.Tracker)
	if err != nil {
		return r, err
	}
	r.requests, err = func(v2 []struct {
		Key   dpa.CheckpointPCCProbeID
		Value CheckpointRequest
	}) (map[dpa.PCCProbeID]request, error) {
		if v2 == nil {
			return nil, nil
		}
		r2 := make(map[dpa.PCCProbeID]request, len(v2))
		for _, pair := range v2 {
			key, err := dpa.DecodeCheckpointPCCProbeID(g, pair.Key)
			if err != nil {
				return nil, err
			}
			value, err := DecodeCheckpointRequest(g, pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r2[key]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r2[key] = value
		}
		return r2, nil
	}(v.Requests)
	if err != nil {
		return r, err
	}
	return r, nil
}
func SaveCheckpointTransport(g checkpointgraph.Encoder, v *Transport) (int, error) {
	if v == nil {
		return 0, nil
	}
	return g.SaveNode("pcc.Transport", v, func() (json.RawMessage, error) {
		data, err := EncodeCheckpointTransport(g, *v)
		if err != nil {
			return nil, err
		}
		return json.Marshal(data)
	})
}
func LoadCheckpointTransport(g checkpointgraph.Decoder, id int) (*Transport, error) {
	if id == 0 {
		return nil, nil
	}
	p := new(Transport)
	result, err := g.LoadNode("pcc.Transport", id, p, func(data json.RawMessage) error {
		var state CheckpointTransport
		if err := checkpointjson.DecodeBounded(data, &state, checkpointjson.ExpandedLimit); err != nil {
			return err
		}
		value, err := DecodeCheckpointTransport(g, state)
		if err != nil {
			return err
		}
		*p = value
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result.(*Transport), nil
}

type CheckpointRequest struct {
	Flow   uint64      `json:"flow"`
	Packet roce.Packet `json:"packet"`
	Frame  []byte      `json:"frame"`
}

func EncodeCheckpointRequest(g checkpointgraph.Encoder, v request) (CheckpointRequest, error) {
	var r CheckpointRequest
	var err error
	r.Flow, err = func() (uint64, error) { return v.flow, nil }()
	if err != nil {
		return r, err
	}
	r.Packet, err = func() (roce.Packet, error) { return v.packet, nil }()
	if err != nil {
		return r, err
	}
	r.Frame, err = func(v3 []byte) ([]byte, error) {
		if v3 == nil {
			return nil, nil
		}
		r3 := make([]byte, len(v3))
		for i := range v3 {
			item, err := func() (byte, error) { return v3[i], nil }()
			if err != nil {
				return r3, err
			}
			r3[i] = item
		}
		return r3, nil
	}(v.frame)
	if err != nil {
		return r, err
	}
	return r, nil
}
func DecodeCheckpointRequest(g checkpointgraph.Decoder, v CheckpointRequest) (request, error) {
	var r request
	var err error
	r.flow, err = func() (uint64, error) { return v.Flow, nil }()
	if err != nil {
		return r, err
	}
	r.packet, err = func() (roce.Packet, error) { return v.Packet, nil }()
	if err != nil {
		return r, err
	}
	r.frame, err = func(v4 []byte) ([]byte, error) {
		if v4 == nil {
			return nil, nil
		}
		r4 := make([]byte, len(v4))
		for i := range v4 {
			item, err := func() (byte, error) { return v4[i], nil }()
			if err != nil {
				return r4, err
			}
			r4[i] = item
		}
		return r4, nil
	}(v.Frame)
	if err != nil {
		return r, err
	}
	return r, nil
}
func SaveCheckpointRequest(g checkpointgraph.Encoder, v *request) (int, error) {
	if v == nil {
		return 0, nil
	}
	return g.SaveNode("pcc.request", v, func() (json.RawMessage, error) {
		data, err := EncodeCheckpointRequest(g, *v)
		if err != nil {
			return nil, err
		}
		return json.Marshal(data)
	})
}
func LoadCheckpointRequest(g checkpointgraph.Decoder, id int) (*request, error) {
	if id == 0 {
		return nil, nil
	}
	p := new(request)
	result, err := g.LoadNode("pcc.request", id, p, func(data json.RawMessage) error {
		var state CheckpointRequest
		if err := checkpointjson.DecodeBounded(data, &state, checkpointjson.ExpandedLimit); err != nil {
			return err
		}
		value, err := DecodeCheckpointRequest(g, state)
		if err != nil {
			return err
		}
		*p = value
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result.(*request), nil
}
