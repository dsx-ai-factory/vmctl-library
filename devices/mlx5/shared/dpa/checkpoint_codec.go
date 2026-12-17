// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
// Code generated from reviewed checkpoint field selections; DO NOT EDIT.
package dpa

import (
	"encoding/json"
	"fmt"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/checkpointgraph"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/checkpointjson"
	"time"
)

type CheckpointControlChannel struct {
	Next     uint16 `json:"next"`
	Request  []byte `json:"request"`
	Reply    []byte `json:"reply"`
	Outbound []byte `json:"outbound"`
	Pending  bool   `json:"pending"`
	Token    uint16 `json:"token"`
	Port     uint8  `json:"port"`
	Command  uint16 `json:"command"`
}

func EncodeCheckpointControlChannel(g checkpointgraph.Encoder, v ControlChannel) (CheckpointControlChannel, error) {
	var r CheckpointControlChannel
	var err error
	r.Next, err = func() (uint16, error) { return v.next, nil }()
	if err != nil {
		return r, err
	}
	r.Request, err = func(v1 []byte) ([]byte, error) {
		if v1 == nil {
			return nil, nil
		}
		r1 := make([]byte, len(v1))
		for i := range v1 {
			item, err := func() (byte, error) { return v1[i], nil }()
			if err != nil {
				return r1, err
			}
			r1[i] = item
		}
		return r1, nil
	}(v.request)
	if err != nil {
		return r, err
	}
	r.Reply, err = func(v2 []byte) ([]byte, error) {
		if v2 == nil {
			return nil, nil
		}
		r2 := make([]byte, len(v2))
		for i := range v2 {
			item, err := func() (byte, error) { return v2[i], nil }()
			if err != nil {
				return r2, err
			}
			r2[i] = item
		}
		return r2, nil
	}(v.reply)
	if err != nil {
		return r, err
	}
	r.Outbound, err = func(v3 []byte) ([]byte, error) {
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
	}(v.outbound)
	if err != nil {
		return r, err
	}
	r.Pending, err = func() (bool, error) { return v.pending, nil }()
	if err != nil {
		return r, err
	}
	r.Token, err = func() (uint16, error) { return v.token, nil }()
	if err != nil {
		return r, err
	}
	r.Port, err = func() (uint8, error) { return v.port, nil }()
	if err != nil {
		return r, err
	}
	r.Command, err = func() (uint16, error) { return v.command, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func DecodeCheckpointControlChannel(g checkpointgraph.Decoder, v CheckpointControlChannel) (ControlChannel, error) {
	var r ControlChannel
	var err error
	r.next, err = func() (uint16, error) { return v.Next, nil }()
	if err != nil {
		return r, err
	}
	r.request, err = func(v4 []byte) ([]byte, error) {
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
	}(v.Request)
	if err != nil {
		return r, err
	}
	r.reply, err = func(v5 []byte) ([]byte, error) {
		if v5 == nil {
			return nil, nil
		}
		r5 := make([]byte, len(v5))
		for i := range v5 {
			item, err := func() (byte, error) { return v5[i], nil }()
			if err != nil {
				return r5, err
			}
			r5[i] = item
		}
		return r5, nil
	}(v.Reply)
	if err != nil {
		return r, err
	}
	r.outbound, err = func(v6 []byte) ([]byte, error) {
		if v6 == nil {
			return nil, nil
		}
		r6 := make([]byte, len(v6))
		for i := range v6 {
			item, err := func() (byte, error) { return v6[i], nil }()
			if err != nil {
				return r6, err
			}
			r6[i] = item
		}
		return r6, nil
	}(v.Outbound)
	if err != nil {
		return r, err
	}
	r.pending, err = func() (bool, error) { return v.Pending, nil }()
	if err != nil {
		return r, err
	}
	r.token, err = func() (uint16, error) { return v.Token, nil }()
	if err != nil {
		return r, err
	}
	r.port, err = func() (uint8, error) { return v.Port, nil }()
	if err != nil {
		return r, err
	}
	r.command, err = func() (uint16, error) { return v.Command, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func SaveCheckpointControlChannel(g checkpointgraph.Encoder, v *ControlChannel) (int, error) {
	if v == nil {
		return 0, nil
	}
	return g.SaveNode("dpa.ControlChannel", v, func() (json.RawMessage, error) {
		data, err := EncodeCheckpointControlChannel(g, *v)
		if err != nil {
			return nil, err
		}
		return json.Marshal(data)
	})
}
func LoadCheckpointControlChannel(g checkpointgraph.Decoder, id int) (*ControlChannel, error) {
	if id == 0 {
		return nil, nil
	}
	p := new(ControlChannel)
	result, err := g.LoadNode("dpa.ControlChannel", id, p, func(data json.RawMessage) error {
		var state CheckpointControlChannel
		if err := checkpointjson.DecodeBounded(data, &state, checkpointjson.ExpandedLimit); err != nil {
			return err
		}
		value, err := DecodeCheckpointControlChannel(g, state)
		if err != nil {
			return err
		}
		*p = value
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result.(*ControlChannel), nil
}

type CheckpointPCCCreate struct {
	Owner              uint16   `json:"Owner"`
	CommandQP          uint32   `json:"CommandQP"`
	Control            byte     `json:"Control"`
	Slot               byte     `json:"Slot"`
	Mode               byte     `json:"Mode"`
	ProbeConfiguration uint64   `json:"ProbeConfiguration"`
	CQs                []uint32 `json:"CQs"`
	Capacity           int      `json:"Capacity"`
}

func EncodeCheckpointPCCCreate(g checkpointgraph.Encoder, v PCCCreate) (CheckpointPCCCreate, error) {
	var r CheckpointPCCCreate
	var err error
	r.Owner, err = func() (uint16, error) { return v.Owner, nil }()
	if err != nil {
		return r, err
	}
	r.CommandQP, err = func() (uint32, error) { return v.CommandQP, nil }()
	if err != nil {
		return r, err
	}
	r.Control, err = func() (byte, error) { return v.Control, nil }()
	if err != nil {
		return r, err
	}
	r.Slot, err = func() (byte, error) { return v.Slot, nil }()
	if err != nil {
		return r, err
	}
	r.Mode, err = func() (byte, error) { return v.Mode, nil }()
	if err != nil {
		return r, err
	}
	r.ProbeConfiguration, err = func() (uint64, error) { return v.ProbeConfiguration, nil }()
	if err != nil {
		return r, err
	}
	r.CQs, err = func(v7 []uint32) ([]uint32, error) {
		if v7 == nil {
			return nil, nil
		}
		r7 := make([]uint32, len(v7))
		for i := range v7 {
			item, err := func() (uint32, error) { return v7[i], nil }()
			if err != nil {
				return r7, err
			}
			r7[i] = item
		}
		return r7, nil
	}(v.CQs)
	if err != nil {
		return r, err
	}
	r.Capacity, err = func() (int, error) { return v.Capacity, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func DecodeCheckpointPCCCreate(g checkpointgraph.Decoder, v CheckpointPCCCreate) (PCCCreate, error) {
	var r PCCCreate
	var err error
	r.Owner, err = func() (uint16, error) { return v.Owner, nil }()
	if err != nil {
		return r, err
	}
	r.CommandQP, err = func() (uint32, error) { return v.CommandQP, nil }()
	if err != nil {
		return r, err
	}
	r.Control, err = func() (byte, error) { return v.Control, nil }()
	if err != nil {
		return r, err
	}
	r.Slot, err = func() (byte, error) { return v.Slot, nil }()
	if err != nil {
		return r, err
	}
	r.Mode, err = func() (byte, error) { return v.Mode, nil }()
	if err != nil {
		return r, err
	}
	r.ProbeConfiguration, err = func() (uint64, error) { return v.ProbeConfiguration, nil }()
	if err != nil {
		return r, err
	}
	r.CQs, err = func(v8 []uint32) ([]uint32, error) {
		if v8 == nil {
			return nil, nil
		}
		r8 := make([]uint32, len(v8))
		for i := range v8 {
			item, err := func() (uint32, error) { return v8[i], nil }()
			if err != nil {
				return r8, err
			}
			r8[i] = item
		}
		return r8, nil
	}(v.CQs)
	if err != nil {
		return r, err
	}
	r.Capacity, err = func() (int, error) { return v.Capacity, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func SaveCheckpointPCCCreate(g checkpointgraph.Encoder, v *PCCCreate) (int, error) {
	if v == nil {
		return 0, nil
	}
	return g.SaveNode("dpa.PCCCreate", v, func() (json.RawMessage, error) {
		data, err := EncodeCheckpointPCCCreate(g, *v)
		if err != nil {
			return nil, err
		}
		return json.Marshal(data)
	})
}
func LoadCheckpointPCCCreate(g checkpointgraph.Decoder, id int) (*PCCCreate, error) {
	if id == 0 {
		return nil, nil
	}
	p := new(PCCCreate)
	result, err := g.LoadNode("dpa.PCCCreate", id, p, func(data json.RawMessage) error {
		var state CheckpointPCCCreate
		if err := checkpointjson.DecodeBounded(data, &state, checkpointjson.ExpandedLimit); err != nil {
			return err
		}
		value, err := DecodeCheckpointPCCCreate(g, state)
		if err != nil {
			return err
		}
		*p = value
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result.(*PCCCreate), nil
}

type CheckpointPCCEvent struct {
	QPN       uint32    `json:"QPN"`
	FlowTag   uint32    `json:"FlowTag"`
	Sequence  uint32    `json:"Sequence"`
	Timestamp uint32    `json:"Timestamp"`
	VHCA      uint16    `json:"VHCA"`
	Type      byte      `json:"Type"`
	Subtype   byte      `json:"Subtype"`
	Port      byte      `json:"Port"`
	Plane     byte      `json:"Plane"`
	Flags     byte      `json:"Flags"`
	HopLimit  byte      `json:"HopLimit"`
	Specific  [4]uint32 `json:"Specific"`
}

func EncodeCheckpointPCCEvent(g checkpointgraph.Encoder, v PCCEvent) (CheckpointPCCEvent, error) {
	var r CheckpointPCCEvent
	var err error
	r.QPN, err = func() (uint32, error) { return v.QPN, nil }()
	if err != nil {
		return r, err
	}
	r.FlowTag, err = func() (uint32, error) { return v.FlowTag, nil }()
	if err != nil {
		return r, err
	}
	r.Sequence, err = func() (uint32, error) { return v.Sequence, nil }()
	if err != nil {
		return r, err
	}
	r.Timestamp, err = func() (uint32, error) { return v.Timestamp, nil }()
	if err != nil {
		return r, err
	}
	r.VHCA, err = func() (uint16, error) { return v.VHCA, nil }()
	if err != nil {
		return r, err
	}
	r.Type, err = func() (byte, error) { return v.Type, nil }()
	if err != nil {
		return r, err
	}
	r.Subtype, err = func() (byte, error) { return v.Subtype, nil }()
	if err != nil {
		return r, err
	}
	r.Port, err = func() (byte, error) { return v.Port, nil }()
	if err != nil {
		return r, err
	}
	r.Plane, err = func() (byte, error) { return v.Plane, nil }()
	if err != nil {
		return r, err
	}
	r.Flags, err = func() (byte, error) { return v.Flags, nil }()
	if err != nil {
		return r, err
	}
	r.HopLimit, err = func() (byte, error) { return v.HopLimit, nil }()
	if err != nil {
		return r, err
	}
	r.Specific, err = func(v9 [4]uint32) ([4]uint32, error) {
		var r9 [4]uint32
		for i := range v9 {
			item, err := func() (uint32, error) { return v9[i], nil }()
			if err != nil {
				return r9, err
			}
			r9[i] = item
		}
		return r9, nil
	}(v.Specific)
	if err != nil {
		return r, err
	}
	return r, nil
}
func DecodeCheckpointPCCEvent(g checkpointgraph.Decoder, v CheckpointPCCEvent) (PCCEvent, error) {
	var r PCCEvent
	var err error
	r.QPN, err = func() (uint32, error) { return v.QPN, nil }()
	if err != nil {
		return r, err
	}
	r.FlowTag, err = func() (uint32, error) { return v.FlowTag, nil }()
	if err != nil {
		return r, err
	}
	r.Sequence, err = func() (uint32, error) { return v.Sequence, nil }()
	if err != nil {
		return r, err
	}
	r.Timestamp, err = func() (uint32, error) { return v.Timestamp, nil }()
	if err != nil {
		return r, err
	}
	r.VHCA, err = func() (uint16, error) { return v.VHCA, nil }()
	if err != nil {
		return r, err
	}
	r.Type, err = func() (byte, error) { return v.Type, nil }()
	if err != nil {
		return r, err
	}
	r.Subtype, err = func() (byte, error) { return v.Subtype, nil }()
	if err != nil {
		return r, err
	}
	r.Port, err = func() (byte, error) { return v.Port, nil }()
	if err != nil {
		return r, err
	}
	r.Plane, err = func() (byte, error) { return v.Plane, nil }()
	if err != nil {
		return r, err
	}
	r.Flags, err = func() (byte, error) { return v.Flags, nil }()
	if err != nil {
		return r, err
	}
	r.HopLimit, err = func() (byte, error) { return v.HopLimit, nil }()
	if err != nil {
		return r, err
	}
	r.Specific, err = func(v10 [4]uint32) ([4]uint32, error) {
		var r10 [4]uint32
		for i := range v10 {
			item, err := func() (uint32, error) { return v10[i], nil }()
			if err != nil {
				return r10, err
			}
			r10[i] = item
		}
		return r10, nil
	}(v.Specific)
	if err != nil {
		return r, err
	}
	return r, nil
}
func SaveCheckpointPCCEvent(g checkpointgraph.Encoder, v *PCCEvent) (int, error) {
	if v == nil {
		return 0, nil
	}
	return g.SaveNode("dpa.PCCEvent", v, func() (json.RawMessage, error) {
		data, err := EncodeCheckpointPCCEvent(g, *v)
		if err != nil {
			return nil, err
		}
		return json.Marshal(data)
	})
}
func LoadCheckpointPCCEvent(g checkpointgraph.Decoder, id int) (*PCCEvent, error) {
	if id == 0 {
		return nil, nil
	}
	p := new(PCCEvent)
	result, err := g.LoadNode("dpa.PCCEvent", id, p, func(data json.RawMessage) error {
		var state CheckpointPCCEvent
		if err := checkpointjson.DecodeBounded(data, &state, checkpointjson.ExpandedLimit); err != nil {
			return err
		}
		value, err := DecodeCheckpointPCCEvent(g, state)
		if err != nil {
			return err
		}
		*p = value
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result.(*PCCEvent), nil
}

type CheckpointPCCEvents struct {
	NextToken uint16 `json:"nextToken"`
	Owner     uint16 `json:"owner"`
	Process   Handle `json:"process"`
	Limit     int    `json:"limit"`
	Pending   []struct {
		Key   uint16
		Value uint64
	} `json:"pending"`
	Closed bool `json:"closed"`
}

func EncodeCheckpointPCCEvents(g checkpointgraph.Encoder, v PCCEvents) (CheckpointPCCEvents, error) {
	var r CheckpointPCCEvents
	var err error
	r.NextToken, err = func() (uint16, error) { return v.nextToken, nil }()
	if err != nil {
		return r, err
	}
	r.Owner, err = func() (uint16, error) { return v.owner, nil }()
	if err != nil {
		return r, err
	}
	r.Process, err = func() (Handle, error) { return v.process, nil }()
	if err != nil {
		return r, err
	}
	r.Limit, err = func() (int, error) { return v.limit, nil }()
	if err != nil {
		return r, err
	}
	r.Pending, err = func(v11 map[uint16]uint64) ([]struct {
		Key   uint16
		Value uint64
	}, error) {
		if v11 == nil {
			return nil, nil
		}
		r11 := make([]struct {
			Key   uint16
			Value uint64
		}, 0, len(v11))
		for key, value := range v11 {
			k, err := func() (uint16, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := func() (uint64, error) { return value, nil }()
			if err != nil {
				return nil, err
			}
			r11 = append(r11, struct {
				Key   uint16
				Value uint64
			}{k, val})
		}
		return r11, nil
	}(v.pending)
	if err != nil {
		return r, err
	}
	r.Closed, err = func() (bool, error) { return v.closed, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func DecodeCheckpointPCCEvents(g checkpointgraph.Decoder, v CheckpointPCCEvents) (PCCEvents, error) {
	var r PCCEvents
	var err error
	r.nextToken, err = func() (uint16, error) { return v.NextToken, nil }()
	if err != nil {
		return r, err
	}
	r.owner, err = func() (uint16, error) { return v.Owner, nil }()
	if err != nil {
		return r, err
	}
	r.process, err = func() (Handle, error) { return v.Process, nil }()
	if err != nil {
		return r, err
	}
	r.limit, err = func() (int, error) { return v.Limit, nil }()
	if err != nil {
		return r, err
	}
	r.pending, err = func(v12 []struct {
		Key   uint16
		Value uint64
	}) (map[uint16]uint64, error) {
		if v12 == nil {
			return nil, nil
		}
		r12 := make(map[uint16]uint64, len(v12))
		for _, pair := range v12 {
			key, err := func() (uint16, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := func() (uint64, error) { return pair.Value, nil }()
			if err != nil {
				return nil, err
			}
			if _, exists := r12[key]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r12[key] = value
		}
		return r12, nil
	}(v.Pending)
	if err != nil {
		return r, err
	}
	r.closed, err = func() (bool, error) { return v.Closed, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func SaveCheckpointPCCEvents(g checkpointgraph.Encoder, v *PCCEvents) (int, error) {
	if v == nil {
		return 0, nil
	}
	return g.SaveNode("dpa.PCCEvents", v, func() (json.RawMessage, error) {
		data, err := EncodeCheckpointPCCEvents(g, *v)
		if err != nil {
			return nil, err
		}
		return json.Marshal(data)
	})
}
func LoadCheckpointPCCEvents(g checkpointgraph.Decoder, id int) (*PCCEvents, error) {
	if id == 0 {
		return nil, nil
	}
	p := new(PCCEvents)
	result, err := g.LoadNode("dpa.PCCEvents", id, p, func(data json.RawMessage) error {
		var state CheckpointPCCEvents
		if err := checkpointjson.DecodeBounded(data, &state, checkpointjson.ExpandedLimit); err != nil {
			return err
		}
		value, err := DecodeCheckpointPCCEvents(g, state)
		if err != nil {
			return err
		}
		*p = value
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result.(*PCCEvents), nil
}

type CheckpointPCCFlowTags struct {
	Generations []uint32 `json:"generations"`
	Live        []bool   `json:"live"`
}

func EncodeCheckpointPCCFlowTags(g checkpointgraph.Encoder, v PCCFlowTags) (CheckpointPCCFlowTags, error) {
	var r CheckpointPCCFlowTags
	var err error
	r.Generations, err = func(v13 []uint32) ([]uint32, error) {
		if v13 == nil {
			return nil, nil
		}
		r13 := make([]uint32, len(v13))
		for i := range v13 {
			item, err := func() (uint32, error) { return v13[i], nil }()
			if err != nil {
				return r13, err
			}
			r13[i] = item
		}
		return r13, nil
	}(v.generations)
	if err != nil {
		return r, err
	}
	r.Live, err = func(v14 []bool) ([]bool, error) {
		if v14 == nil {
			return nil, nil
		}
		r14 := make([]bool, len(v14))
		for i := range v14 {
			item, err := func() (bool, error) { return v14[i], nil }()
			if err != nil {
				return r14, err
			}
			r14[i] = item
		}
		return r14, nil
	}(v.live)
	if err != nil {
		return r, err
	}
	return r, nil
}
func DecodeCheckpointPCCFlowTags(g checkpointgraph.Decoder, v CheckpointPCCFlowTags) (PCCFlowTags, error) {
	var r PCCFlowTags
	var err error
	r.generations, err = func(v15 []uint32) ([]uint32, error) {
		if v15 == nil {
			return nil, nil
		}
		r15 := make([]uint32, len(v15))
		for i := range v15 {
			item, err := func() (uint32, error) { return v15[i], nil }()
			if err != nil {
				return r15, err
			}
			r15[i] = item
		}
		return r15, nil
	}(v.Generations)
	if err != nil {
		return r, err
	}
	r.live, err = func(v16 []bool) ([]bool, error) {
		if v16 == nil {
			return nil, nil
		}
		r16 := make([]bool, len(v16))
		for i := range v16 {
			item, err := func() (bool, error) { return v16[i], nil }()
			if err != nil {
				return r16, err
			}
			r16[i] = item
		}
		return r16, nil
	}(v.Live)
	if err != nil {
		return r, err
	}
	return r, nil
}
func SaveCheckpointPCCFlowTags(g checkpointgraph.Encoder, v *PCCFlowTags) (int, error) {
	if v == nil {
		return 0, nil
	}
	return g.SaveNode("dpa.PCCFlowTags", v, func() (json.RawMessage, error) {
		data, err := EncodeCheckpointPCCFlowTags(g, *v)
		if err != nil {
			return nil, err
		}
		return json.Marshal(data)
	})
}
func LoadCheckpointPCCFlowTags(g checkpointgraph.Decoder, id int) (*PCCFlowTags, error) {
	if id == 0 {
		return nil, nil
	}
	p := new(PCCFlowTags)
	result, err := g.LoadNode("dpa.PCCFlowTags", id, p, func(data json.RawMessage) error {
		var state CheckpointPCCFlowTags
		if err := checkpointjson.DecodeBounded(data, &state, checkpointjson.ExpandedLimit); err != nil {
			return err
		}
		value, err := DecodeCheckpointPCCFlowTags(g, state)
		if err != nil {
			return err
		}
		*p = value
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result.(*PCCFlowTags), nil
}

type CheckpointPCCProbeID struct {
	Owner    uint16 `json:"Owner"`
	Process  Handle `json:"Process"`
	Sequence uint64 `json:"Sequence"`
}

func EncodeCheckpointPCCProbeID(g checkpointgraph.Encoder, v PCCProbeID) (CheckpointPCCProbeID, error) {
	var r CheckpointPCCProbeID
	var err error
	r.Owner, err = func() (uint16, error) { return v.Owner, nil }()
	if err != nil {
		return r, err
	}
	r.Process, err = func() (Handle, error) { return v.Process, nil }()
	if err != nil {
		return r, err
	}
	r.Sequence, err = func() (uint64, error) { return v.Sequence, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func DecodeCheckpointPCCProbeID(g checkpointgraph.Decoder, v CheckpointPCCProbeID) (PCCProbeID, error) {
	var r PCCProbeID
	var err error
	r.Owner, err = func() (uint16, error) { return v.Owner, nil }()
	if err != nil {
		return r, err
	}
	r.Process, err = func() (Handle, error) { return v.Process, nil }()
	if err != nil {
		return r, err
	}
	r.Sequence, err = func() (uint64, error) { return v.Sequence, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func SaveCheckpointPCCProbeID(g checkpointgraph.Encoder, v *PCCProbeID) (int, error) {
	if v == nil {
		return 0, nil
	}
	return g.SaveNode("dpa.PCCProbeID", v, func() (json.RawMessage, error) {
		data, err := EncodeCheckpointPCCProbeID(g, *v)
		if err != nil {
			return nil, err
		}
		return json.Marshal(data)
	})
}
func LoadCheckpointPCCProbeID(g checkpointgraph.Decoder, id int) (*PCCProbeID, error) {
	if id == 0 {
		return nil, nil
	}
	p := new(PCCProbeID)
	result, err := g.LoadNode("dpa.PCCProbeID", id, p, func(data json.RawMessage) error {
		var state CheckpointPCCProbeID
		if err := checkpointjson.DecodeBounded(data, &state, checkpointjson.ExpandedLimit); err != nil {
			return err
		}
		value, err := DecodeCheckpointPCCProbeID(g, state)
		if err != nil {
			return err
		}
		*p = value
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result.(*PCCProbeID), nil
}

type CheckpointPCCProbeResult struct {
	Flow           uint64 `json:"Flow"`
	Sent           uint32 `json:"Sent"`
	RemoteReceived uint32 `json:"RemoteReceived"`
	RemoteSent     uint32 `json:"RemoteSent"`
	Received       uint32 `json:"Received"`
}

func EncodeCheckpointPCCProbeResult(g checkpointgraph.Encoder, v PCCProbeResult) (CheckpointPCCProbeResult, error) {
	var r CheckpointPCCProbeResult
	var err error
	r.Flow, err = func() (uint64, error) { return v.Flow, nil }()
	if err != nil {
		return r, err
	}
	r.Sent, err = func() (uint32, error) { return v.Sent, nil }()
	if err != nil {
		return r, err
	}
	r.RemoteReceived, err = func() (uint32, error) { return v.RemoteReceived, nil }()
	if err != nil {
		return r, err
	}
	r.RemoteSent, err = func() (uint32, error) { return v.RemoteSent, nil }()
	if err != nil {
		return r, err
	}
	r.Received, err = func() (uint32, error) { return v.Received, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func DecodeCheckpointPCCProbeResult(g checkpointgraph.Decoder, v CheckpointPCCProbeResult) (PCCProbeResult, error) {
	var r PCCProbeResult
	var err error
	r.Flow, err = func() (uint64, error) { return v.Flow, nil }()
	if err != nil {
		return r, err
	}
	r.Sent, err = func() (uint32, error) { return v.Sent, nil }()
	if err != nil {
		return r, err
	}
	r.RemoteReceived, err = func() (uint32, error) { return v.RemoteReceived, nil }()
	if err != nil {
		return r, err
	}
	r.RemoteSent, err = func() (uint32, error) { return v.RemoteSent, nil }()
	if err != nil {
		return r, err
	}
	r.Received, err = func() (uint32, error) { return v.Received, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func SaveCheckpointPCCProbeResult(g checkpointgraph.Encoder, v *PCCProbeResult) (int, error) {
	if v == nil {
		return 0, nil
	}
	return g.SaveNode("dpa.PCCProbeResult", v, func() (json.RawMessage, error) {
		data, err := EncodeCheckpointPCCProbeResult(g, *v)
		if err != nil {
			return nil, err
		}
		return json.Marshal(data)
	})
}
func LoadCheckpointPCCProbeResult(g checkpointgraph.Decoder, id int) (*PCCProbeResult, error) {
	if id == 0 {
		return nil, nil
	}
	p := new(PCCProbeResult)
	result, err := g.LoadNode("dpa.PCCProbeResult", id, p, func(data json.RawMessage) error {
		var state CheckpointPCCProbeResult
		if err := checkpointjson.DecodeBounded(data, &state, checkpointjson.ExpandedLimit); err != nil {
			return err
		}
		value, err := DecodeCheckpointPCCProbeResult(g, state)
		if err != nil {
			return err
		}
		*p = value
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result.(*PCCProbeResult), nil
}

type CheckpointPCCProbes struct {
	Owner   uint16        `json:"owner"`
	Process Handle        `json:"process"`
	Next    uint64        `json:"next"`
	Limit   int           `json:"limit"`
	Timeout time.Duration `json:"timeout"`
	Closed  bool          `json:"closed"`
	Pending []struct {
		Key   CheckpointPCCProbeID
		Value CheckpointPccProbe
	} `json:"pending"`
	Flows []struct {
		Key   uint64
		Value CheckpointPCCProbeID
	} `json:"flows"`
}

func EncodeCheckpointPCCProbes(g checkpointgraph.Encoder, v PCCProbes) (CheckpointPCCProbes, error) {
	var r CheckpointPCCProbes
	var err error
	if g.DiscardNetworkTraffic() {
		v.pending = make(map[PCCProbeID]pccProbe)
		v.flows = make(map[uint64]PCCProbeID)
	}
	r.Owner, err = func() (uint16, error) { return v.owner, nil }()
	if err != nil {
		return r, err
	}
	r.Process, err = func() (Handle, error) { return v.process, nil }()
	if err != nil {
		return r, err
	}
	r.Next, err = func() (uint64, error) { return v.next, nil }()
	if err != nil {
		return r, err
	}
	r.Limit, err = func() (int, error) { return v.limit, nil }()
	if err != nil {
		return r, err
	}
	r.Timeout, err = func() (time.Duration, error) { return v.timeout, nil }()
	if err != nil {
		return r, err
	}
	r.Closed, err = func() (bool, error) { return v.closed, nil }()
	if err != nil {
		return r, err
	}
	r.Pending, err = func(v17 map[PCCProbeID]pccProbe) ([]struct {
		Key   CheckpointPCCProbeID
		Value CheckpointPccProbe
	}, error) {
		if v17 == nil {
			return nil, nil
		}
		r17 := make([]struct {
			Key   CheckpointPCCProbeID
			Value CheckpointPccProbe
		}, 0, len(v17))
		for key, value := range v17 {
			k, err := EncodeCheckpointPCCProbeID(g, key)
			if err != nil {
				return nil, err
			}
			val, err := EncodeCheckpointPccProbe(g, value)
			if err != nil {
				return nil, err
			}
			r17 = append(r17, struct {
				Key   CheckpointPCCProbeID
				Value CheckpointPccProbe
			}{k, val})
		}
		return r17, nil
	}(v.pending)
	if err != nil {
		return r, err
	}
	r.Flows, err = func(v18 map[uint64]PCCProbeID) ([]struct {
		Key   uint64
		Value CheckpointPCCProbeID
	}, error) {
		if v18 == nil {
			return nil, nil
		}
		r18 := make([]struct {
			Key   uint64
			Value CheckpointPCCProbeID
		}, 0, len(v18))
		for key, value := range v18 {
			k, err := func() (uint64, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := EncodeCheckpointPCCProbeID(g, value)
			if err != nil {
				return nil, err
			}
			r18 = append(r18, struct {
				Key   uint64
				Value CheckpointPCCProbeID
			}{k, val})
		}
		return r18, nil
	}(v.flows)
	if err != nil {
		return r, err
	}
	return r, nil
}
func DecodeCheckpointPCCProbes(g checkpointgraph.Decoder, v CheckpointPCCProbes) (PCCProbes, error) {
	var r PCCProbes
	var err error
	r.owner, err = func() (uint16, error) { return v.Owner, nil }()
	if err != nil {
		return r, err
	}
	r.process, err = func() (Handle, error) { return v.Process, nil }()
	if err != nil {
		return r, err
	}
	r.next, err = func() (uint64, error) { return v.Next, nil }()
	if err != nil {
		return r, err
	}
	r.limit, err = func() (int, error) { return v.Limit, nil }()
	if err != nil {
		return r, err
	}
	r.timeout, err = func() (time.Duration, error) { return v.Timeout, nil }()
	if err != nil {
		return r, err
	}
	r.closed, err = func() (bool, error) { return v.Closed, nil }()
	if err != nil {
		return r, err
	}
	r.pending, err = func(v19 []struct {
		Key   CheckpointPCCProbeID
		Value CheckpointPccProbe
	}) (map[PCCProbeID]pccProbe, error) {
		if v19 == nil {
			return nil, nil
		}
		r19 := make(map[PCCProbeID]pccProbe, len(v19))
		for _, pair := range v19 {
			key, err := DecodeCheckpointPCCProbeID(g, pair.Key)
			if err != nil {
				return nil, err
			}
			value, err := DecodeCheckpointPccProbe(g, pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r19[key]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r19[key] = value
		}
		return r19, nil
	}(v.Pending)
	if err != nil {
		return r, err
	}
	r.flows, err = func(v20 []struct {
		Key   uint64
		Value CheckpointPCCProbeID
	}) (map[uint64]PCCProbeID, error) {
		if v20 == nil {
			return nil, nil
		}
		r20 := make(map[uint64]PCCProbeID, len(v20))
		for _, pair := range v20 {
			key, err := func() (uint64, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := DecodeCheckpointPCCProbeID(g, pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r20[key]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r20[key] = value
		}
		return r20, nil
	}(v.Flows)
	if err != nil {
		return r, err
	}
	return r, nil
}
func SaveCheckpointPCCProbes(g checkpointgraph.Encoder, v *PCCProbes) (int, error) {
	if v == nil {
		return 0, nil
	}
	return g.SaveNode("dpa.PCCProbes", v, func() (json.RawMessage, error) {
		data, err := EncodeCheckpointPCCProbes(g, *v)
		if err != nil {
			return nil, err
		}
		return json.Marshal(data)
	})
}
func LoadCheckpointPCCProbes(g checkpointgraph.Decoder, id int) (*PCCProbes, error) {
	if id == 0 {
		return nil, nil
	}
	p := new(PCCProbes)
	result, err := g.LoadNode("dpa.PCCProbes", id, p, func(data json.RawMessage) error {
		var state CheckpointPCCProbes
		if err := checkpointjson.DecodeBounded(data, &state, checkpointjson.ExpandedLimit); err != nil {
			return err
		}
		value, err := DecodeCheckpointPCCProbes(g, state)
		if err != nil {
			return err
		}
		*p = value
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result.(*PCCProbes), nil
}

type CheckpointPCCSlot struct {
	Present       bool   `json:"Present"`
	Mode          byte   `json:"Mode"`
	Configuration uint64 `json:"Configuration"`
}

func EncodeCheckpointPCCSlot(g checkpointgraph.Encoder, v PCCSlot) (CheckpointPCCSlot, error) {
	var r CheckpointPCCSlot
	var err error
	r.Present, err = func() (bool, error) { return v.Present, nil }()
	if err != nil {
		return r, err
	}
	r.Mode, err = func() (byte, error) { return v.Mode, nil }()
	if err != nil {
		return r, err
	}
	r.Configuration, err = func() (uint64, error) { return v.Configuration, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func DecodeCheckpointPCCSlot(g checkpointgraph.Decoder, v CheckpointPCCSlot) (PCCSlot, error) {
	var r PCCSlot
	var err error
	r.Present, err = func() (bool, error) { return v.Present, nil }()
	if err != nil {
		return r, err
	}
	r.Mode, err = func() (byte, error) { return v.Mode, nil }()
	if err != nil {
		return r, err
	}
	r.Configuration, err = func() (uint64, error) { return v.Configuration, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func SaveCheckpointPCCSlot(g checkpointgraph.Encoder, v *PCCSlot) (int, error) {
	if v == nil {
		return 0, nil
	}
	return g.SaveNode("dpa.PCCSlot", v, func() (json.RawMessage, error) {
		data, err := EncodeCheckpointPCCSlot(g, *v)
		if err != nil {
			return nil, err
		}
		return json.Marshal(data)
	})
}
func LoadCheckpointPCCSlot(g checkpointgraph.Decoder, id int) (*PCCSlot, error) {
	if id == 0 {
		return nil, nil
	}
	p := new(PCCSlot)
	result, err := g.LoadNode("dpa.PCCSlot", id, p, func(data json.RawMessage) error {
		var state CheckpointPCCSlot
		if err := checkpointjson.DecodeBounded(data, &state, checkpointjson.ExpandedLimit); err != nil {
			return err
		}
		value, err := DecodeCheckpointPCCSlot(g, state)
		if err != nil {
			return err
		}
		*p = value
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result.(*PCCSlot), nil
}

type CheckpointPCCSlots struct {
	Slots [8]CheckpointPCCSlot `json:"slots"`
}

func EncodeCheckpointPCCSlots(g checkpointgraph.Encoder, v PCCSlots) (CheckpointPCCSlots, error) {
	var r CheckpointPCCSlots
	var err error
	r.Slots, err = func(v21 [8]PCCSlot) ([8]CheckpointPCCSlot, error) {
		var r21 [8]CheckpointPCCSlot
		for i := range v21 {
			item, err := EncodeCheckpointPCCSlot(g, v21[i])
			if err != nil {
				return r21, err
			}
			r21[i] = item
		}
		return r21, nil
	}(v.slots)
	if err != nil {
		return r, err
	}
	return r, nil
}
func DecodeCheckpointPCCSlots(g checkpointgraph.Decoder, v CheckpointPCCSlots) (PCCSlots, error) {
	var r PCCSlots
	var err error
	r.slots, err = func(v22 [8]CheckpointPCCSlot) ([8]PCCSlot, error) {
		var r22 [8]PCCSlot
		for i := range v22 {
			item, err := DecodeCheckpointPCCSlot(g, v22[i])
			if err != nil {
				return r22, err
			}
			r22[i] = item
		}
		return r22, nil
	}(v.Slots)
	if err != nil {
		return r, err
	}
	return r, nil
}
func SaveCheckpointPCCSlots(g checkpointgraph.Encoder, v *PCCSlots) (int, error) {
	if v == nil {
		return 0, nil
	}
	return g.SaveNode("dpa.PCCSlots", v, func() (json.RawMessage, error) {
		data, err := EncodeCheckpointPCCSlots(g, *v)
		if err != nil {
			return nil, err
		}
		return json.Marshal(data)
	})
}
func LoadCheckpointPCCSlots(g checkpointgraph.Decoder, id int) (*PCCSlots, error) {
	if id == 0 {
		return nil, nil
	}
	p := new(PCCSlots)
	result, err := g.LoadNode("dpa.PCCSlots", id, p, func(data json.RawMessage) error {
		var state CheckpointPCCSlots
		if err := checkpointjson.DecodeBounded(data, &state, checkpointjson.ExpandedLimit); err != nil {
			return err
		}
		value, err := DecodeCheckpointPCCSlots(g, state)
		if err != nil {
			return err
		}
		*p = value
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result.(*PCCSlots), nil
}

type CheckpointProcesses struct {
	Entries []struct {
		Key   Handle
		Value CheckpointProcess
	} `json:"entries"`
	Next              Handle `json:"next"`
	NextUARBinding    uint64 `json:"nextUARBinding"`
	NextWindowBinding uint64 `json:"nextWindowBinding"`
	NextOutboxBinding uint64 `json:"nextOutboxBinding"`
	NextMemoryObject  uint32 `json:"nextMemoryObject"`
	NextDUMEM         uint32 `json:"nextDUMEM"`
	MemoryObjects     []struct {
		Key   uint32
		Value CheckpointMemoryObject
	} `json:"memoryObjects"`
	MaxProcesses    int    `json:"maxProcesses"`
	MaxRegions      int    `json:"maxRegions"`
	BytesPerProcess uint64 `json:"bytesPerProcess"`
}

func EncodeCheckpointProcesses(g checkpointgraph.Encoder, v *Processes) (CheckpointProcesses, error) {
	var r CheckpointProcesses
	var err error
	v.mu.data.Lock()
	defer v.mu.data.Unlock()
	if !v.mu.frozen {
		return r, fmt.Errorf("DPA checkpoint requires a freeze lease")
	}
	r.Entries, err = func(v23 map[Handle]process) ([]struct {
		Key   Handle
		Value CheckpointProcess
	}, error) {
		if v23 == nil {
			return nil, nil
		}
		r23 := make([]struct {
			Key   Handle
			Value CheckpointProcess
		}, 0, len(v23))
		for key, value := range v23 {
			k, err := func() (Handle, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := EncodeCheckpointProcess(g, value)
			if err != nil {
				return nil, err
			}
			r23 = append(r23, struct {
				Key   Handle
				Value CheckpointProcess
			}{k, val})
		}
		return r23, nil
	}(v.entries)
	if err != nil {
		return r, err
	}
	r.Next, err = func() (Handle, error) { return v.next, nil }()
	if err != nil {
		return r, err
	}
	r.NextUARBinding, err = func() (uint64, error) { return v.nextUARBinding, nil }()
	if err != nil {
		return r, err
	}
	r.NextWindowBinding, err = func() (uint64, error) { return v.nextWindowBinding, nil }()
	if err != nil {
		return r, err
	}
	r.NextOutboxBinding, err = func() (uint64, error) { return v.nextOutboxBinding, nil }()
	if err != nil {
		return r, err
	}
	r.NextMemoryObject, err = func() (uint32, error) { return v.nextMemoryObject, nil }()
	if err != nil {
		return r, err
	}
	r.NextDUMEM, err = func() (uint32, error) { return v.nextDUMEM, nil }()
	if err != nil {
		return r, err
	}
	r.MemoryObjects, err = func(v24 map[uint32]memoryObject) ([]struct {
		Key   uint32
		Value CheckpointMemoryObject
	}, error) {
		if v24 == nil {
			return nil, nil
		}
		r24 := make([]struct {
			Key   uint32
			Value CheckpointMemoryObject
		}, 0, len(v24))
		for key, value := range v24 {
			k, err := func() (uint32, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := EncodeCheckpointMemoryObject(g, value)
			if err != nil {
				return nil, err
			}
			r24 = append(r24, struct {
				Key   uint32
				Value CheckpointMemoryObject
			}{k, val})
		}
		return r24, nil
	}(v.memoryObjects)
	if err != nil {
		return r, err
	}
	r.MaxProcesses, err = func() (int, error) { return v.maxProcesses, nil }()
	if err != nil {
		return r, err
	}
	r.MaxRegions, err = func() (int, error) { return v.maxRegions, nil }()
	if err != nil {
		return r, err
	}
	r.BytesPerProcess, err = func() (uint64, error) { return v.bytesPerProcess, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func DecodeCheckpointProcesses(g checkpointgraph.Decoder, v CheckpointProcesses) (*Processes, error) {
	r := new(Processes)
	var err error
	r.entries, err = func(v25 []struct {
		Key   Handle
		Value CheckpointProcess
	}) (map[Handle]process, error) {
		if v25 == nil {
			return nil, nil
		}
		r25 := make(map[Handle]process, len(v25))
		for _, pair := range v25 {
			key, err := func() (Handle, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := DecodeCheckpointProcess(g, pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r25[key]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r25[key] = value
		}
		return r25, nil
	}(v.Entries)
	if err != nil {
		return r, err
	}
	r.next, err = func() (Handle, error) { return v.Next, nil }()
	if err != nil {
		return r, err
	}
	r.nextUARBinding, err = func() (uint64, error) { return v.NextUARBinding, nil }()
	if err != nil {
		return r, err
	}
	r.nextWindowBinding, err = func() (uint64, error) { return v.NextWindowBinding, nil }()
	if err != nil {
		return r, err
	}
	r.nextOutboxBinding, err = func() (uint64, error) { return v.NextOutboxBinding, nil }()
	if err != nil {
		return r, err
	}
	r.nextMemoryObject, err = func() (uint32, error) { return v.NextMemoryObject, nil }()
	if err != nil {
		return r, err
	}
	r.nextDUMEM, err = func() (uint32, error) { return v.NextDUMEM, nil }()
	if err != nil {
		return r, err
	}
	r.memoryObjects, err = func(v26 []struct {
		Key   uint32
		Value CheckpointMemoryObject
	}) (map[uint32]memoryObject, error) {
		if v26 == nil {
			return nil, nil
		}
		r26 := make(map[uint32]memoryObject, len(v26))
		for _, pair := range v26 {
			key, err := func() (uint32, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := DecodeCheckpointMemoryObject(g, pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r26[key]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r26[key] = value
		}
		return r26, nil
	}(v.MemoryObjects)
	if err != nil {
		return r, err
	}
	r.maxProcesses, err = func() (int, error) { return v.MaxProcesses, nil }()
	if err != nil {
		return r, err
	}
	r.maxRegions, err = func() (int, error) { return v.MaxRegions, nil }()
	if err != nil {
		return r, err
	}
	r.bytesPerProcess, err = func() (uint64, error) { return v.BytesPerProcess, nil }()
	if err != nil {
		return r, err
	}
	r.checkpointUnbound = true
	return r, nil
}
func SaveCheckpointProcesses(g checkpointgraph.Encoder, v *Processes) (int, error) {
	if v == nil {
		return 0, nil
	}
	return g.SaveNode("dpa.Processes", v, func() (json.RawMessage, error) {
		data, err := EncodeCheckpointProcesses(g, v)
		if err != nil {
			return nil, err
		}
		return json.Marshal(data)
	})
}
func LoadCheckpointProcesses(g checkpointgraph.Decoder, id int) (*Processes, error) {
	if id == 0 {
		return nil, nil
	}
	p := new(Processes)
	result, err := g.LoadNode("dpa.Processes", id, p, func(data json.RawMessage) error {
		var state CheckpointProcesses
		if err := checkpointjson.DecodeBounded(data, &state, checkpointjson.ExpandedLimit); err != nil {
			return err
		}
		value, err := DecodeCheckpointProcesses(g, state)
		if err != nil {
			return err
		}
		p.entries = value.entries
		p.next = value.next
		p.nextUARBinding = value.nextUARBinding
		p.nextWindowBinding = value.nextWindowBinding
		p.nextOutboxBinding = value.nextOutboxBinding
		p.nextMemoryObject = value.nextMemoryObject
		p.nextDUMEM = value.nextDUMEM
		p.memoryObjects = value.memoryObjects
		p.maxProcesses = value.maxProcesses
		p.maxRegions = value.maxRegions
		p.bytesPerProcess = value.bytesPerProcess
		p.checkpointUnbound = true
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result.(*Processes), nil
}

type CheckpointSpace struct {
	Regions    []CheckpointRegion `json:"regions"`
	Limit      uint64             `json:"limit"`
	Used       uint64             `json:"used"`
	MaxRegions int                `json:"maxRegions"`
	Closed     bool               `json:"closed"`
}

func EncodeCheckpointSpace(g checkpointgraph.Encoder, v *Space) (CheckpointSpace, error) {
	var r CheckpointSpace
	var err error
	r.Regions, err = func(v27 []region) ([]CheckpointRegion, error) {
		if v27 == nil {
			return nil, nil
		}
		r27 := make([]CheckpointRegion, len(v27))
		for i := range v27 {
			item, err := EncodeCheckpointRegion(g, v27[i])
			if err != nil {
				return r27, err
			}
			r27[i] = item
		}
		return r27, nil
	}(v.regions)
	if err != nil {
		return r, err
	}
	r.Limit, err = func() (uint64, error) { return v.limit, nil }()
	if err != nil {
		return r, err
	}
	r.Used, err = func() (uint64, error) { return v.used, nil }()
	if err != nil {
		return r, err
	}
	r.MaxRegions, err = func() (int, error) { return v.maxRegions, nil }()
	if err != nil {
		return r, err
	}
	r.Closed, err = func() (bool, error) { return v.closed, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func DecodeCheckpointSpace(g checkpointgraph.Decoder, v CheckpointSpace) (*Space, error) {
	r := new(Space)
	var err error
	r.regions, err = func(v28 []CheckpointRegion) ([]region, error) {
		if v28 == nil {
			return nil, nil
		}
		r28 := make([]region, len(v28))
		for i := range v28 {
			item, err := DecodeCheckpointRegion(g, v28[i])
			if err != nil {
				return r28, err
			}
			r28[i] = item
		}
		return r28, nil
	}(v.Regions)
	if err != nil {
		return r, err
	}
	r.limit, err = func() (uint64, error) { return v.Limit, nil }()
	if err != nil {
		return r, err
	}
	r.used, err = func() (uint64, error) { return v.Used, nil }()
	if err != nil {
		return r, err
	}
	r.maxRegions, err = func() (int, error) { return v.MaxRegions, nil }()
	if err != nil {
		return r, err
	}
	r.closed, err = func() (bool, error) { return v.Closed, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func SaveCheckpointSpace(g checkpointgraph.Encoder, v *Space) (int, error) {
	if v == nil {
		return 0, nil
	}
	return g.SaveNode("dpa.Space", v, func() (json.RawMessage, error) {
		data, err := EncodeCheckpointSpace(g, v)
		if err != nil {
			return nil, err
		}
		return json.Marshal(data)
	})
}
func LoadCheckpointSpace(g checkpointgraph.Decoder, id int) (*Space, error) {
	if id == 0 {
		return nil, nil
	}
	p := new(Space)
	result, err := g.LoadNode("dpa.Space", id, p, func(data json.RawMessage) error {
		var state CheckpointSpace
		if err := checkpointjson.DecodeBounded(data, &state, checkpointjson.ExpandedLimit); err != nil {
			return err
		}
		value, err := DecodeCheckpointSpace(g, state)
		if err != nil {
			return err
		}
		p.regions = value.regions
		p.limit = value.limit
		p.used = value.used
		p.maxRegions = value.maxRegions
		p.closed = value.closed
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result.(*Space), nil
}

type CheckpointThread struct {
	Outbox           CheckpointOutboxSelection    `json:"outbox"`
	Allocation       int                          `json:"allocation"`
	Windows          [2]CheckpointWindowSelection `json:"windows"`
	X                [32]uint64                   `json:"X"`
	PC               uint64                       `json:"PC"`
	Retired          uint64                       `json:"Retired"`
	SelectedUAR      uint16                       `json:"SelectedUAR"`
	HasSelectedUAR   bool                         `json:"HasSelectedUAR"`
	SelectedProcess  Handle                       `json:"selectedProcess"`
	SelectedMemory   int                          `json:"selectedMemory"`
	SelectedBinding  uint64                       `json:"selectedBinding"`
	ExecutionMemory  int                          `json:"executionMemory"`
	ExecutionProcess Handle                       `json:"executionProcess"`
	StartX           [32]uint64                   `json:"startX"`
	StartPC          uint64                       `json:"startPC"`
	Stopped          bool                         `json:"stopped"`
	StopReason       ThreadStopReason             `json:"stopReason"`
	Started          bool                         `json:"started"`
	PendingWake      bool                         `json:"pendingWake"`
	Fault            *CheckpointFault             `json:"fault"`
}

func EncodeCheckpointThread(g checkpointgraph.Encoder, v Thread) (CheckpointThread, error) {
	var r CheckpointThread
	var err error
	r.Outbox, err = EncodeCheckpointOutboxSelection(g, v.outbox)
	if err != nil {
		return r, err
	}
	r.Allocation, err = SaveCheckpointThreadAllocation(g, v.allocation)
	if err != nil {
		return r, err
	}
	r.Windows, err = func(v29 [2]windowSelection) ([2]CheckpointWindowSelection, error) {
		var r29 [2]CheckpointWindowSelection
		for i := range v29 {
			item, err := EncodeCheckpointWindowSelection(g, v29[i])
			if err != nil {
				return r29, err
			}
			r29[i] = item
		}
		return r29, nil
	}(v.windows)
	if err != nil {
		return r, err
	}
	r.X, err = func(v30 [32]uint64) ([32]uint64, error) {
		var r30 [32]uint64
		for i := range v30 {
			item, err := func() (uint64, error) { return v30[i], nil }()
			if err != nil {
				return r30, err
			}
			r30[i] = item
		}
		return r30, nil
	}(v.X)
	if err != nil {
		return r, err
	}
	r.PC, err = func() (uint64, error) { return v.PC, nil }()
	if err != nil {
		return r, err
	}
	r.Retired, err = func() (uint64, error) { return v.Retired, nil }()
	if err != nil {
		return r, err
	}
	r.SelectedUAR, err = func() (uint16, error) { return v.SelectedUAR, nil }()
	if err != nil {
		return r, err
	}
	r.HasSelectedUAR, err = func() (bool, error) { return v.HasSelectedUAR, nil }()
	if err != nil {
		return r, err
	}
	r.SelectedProcess, err = func() (Handle, error) { return v.selectedProcess, nil }()
	if err != nil {
		return r, err
	}
	r.SelectedMemory, err = SaveCheckpointSpace(g, v.selectedMemory)
	if err != nil {
		return r, err
	}
	r.SelectedBinding, err = func() (uint64, error) { return v.selectedBinding, nil }()
	if err != nil {
		return r, err
	}
	r.ExecutionMemory, err = SaveCheckpointSpace(g, v.executionMemory)
	if err != nil {
		return r, err
	}
	r.ExecutionProcess, err = func() (Handle, error) { return v.executionProcess, nil }()
	if err != nil {
		return r, err
	}
	r.StartX, err = func(v31 [32]uint64) ([32]uint64, error) {
		var r31 [32]uint64
		for i := range v31 {
			item, err := func() (uint64, error) { return v31[i], nil }()
			if err != nil {
				return r31, err
			}
			r31[i] = item
		}
		return r31, nil
	}(v.startX)
	if err != nil {
		return r, err
	}
	r.StartPC, err = func() (uint64, error) { return v.startPC, nil }()
	if err != nil {
		return r, err
	}
	r.Stopped, err = func() (bool, error) { return v.stopped, nil }()
	if err != nil {
		return r, err
	}
	r.StopReason, err = func() (ThreadStopReason, error) { return v.stopReason, nil }()
	if err != nil {
		return r, err
	}
	r.Started, err = func() (bool, error) { return v.started, nil }()
	if err != nil {
		return r, err
	}
	r.PendingWake, err = func() (bool, error) { return v.pendingWake, nil }()
	if err != nil {
		return r, err
	}
	r.Fault, err = encodeCheckpointFault(v.fault, 0)
	if err != nil {
		return r, err
	}
	return r, nil
}
func DecodeCheckpointThread(g checkpointgraph.Decoder, v CheckpointThread) (Thread, error) {
	var r Thread
	var err error
	r.outbox, err = DecodeCheckpointOutboxSelection(g, v.Outbox)
	if err != nil {
		return r, err
	}
	r.allocation, err = LoadCheckpointThreadAllocation(g, v.Allocation)
	if err != nil {
		return r, err
	}
	r.windows, err = func(v32 [2]CheckpointWindowSelection) ([2]windowSelection, error) {
		var r32 [2]windowSelection
		for i := range v32 {
			item, err := DecodeCheckpointWindowSelection(g, v32[i])
			if err != nil {
				return r32, err
			}
			r32[i] = item
		}
		return r32, nil
	}(v.Windows)
	if err != nil {
		return r, err
	}
	r.X, err = func(v33 [32]uint64) ([32]uint64, error) {
		var r33 [32]uint64
		for i := range v33 {
			item, err := func() (uint64, error) { return v33[i], nil }()
			if err != nil {
				return r33, err
			}
			r33[i] = item
		}
		return r33, nil
	}(v.X)
	if err != nil {
		return r, err
	}
	r.PC, err = func() (uint64, error) { return v.PC, nil }()
	if err != nil {
		return r, err
	}
	r.Retired, err = func() (uint64, error) { return v.Retired, nil }()
	if err != nil {
		return r, err
	}
	r.SelectedUAR, err = func() (uint16, error) { return v.SelectedUAR, nil }()
	if err != nil {
		return r, err
	}
	r.HasSelectedUAR, err = func() (bool, error) { return v.HasSelectedUAR, nil }()
	if err != nil {
		return r, err
	}
	r.selectedProcess, err = func() (Handle, error) { return v.SelectedProcess, nil }()
	if err != nil {
		return r, err
	}
	r.selectedMemory, err = LoadCheckpointSpace(g, v.SelectedMemory)
	if err != nil {
		return r, err
	}
	r.selectedBinding, err = func() (uint64, error) { return v.SelectedBinding, nil }()
	if err != nil {
		return r, err
	}
	r.executionMemory, err = LoadCheckpointSpace(g, v.ExecutionMemory)
	if err != nil {
		return r, err
	}
	r.executionProcess, err = func() (Handle, error) { return v.ExecutionProcess, nil }()
	if err != nil {
		return r, err
	}
	r.startX, err = func(v34 [32]uint64) ([32]uint64, error) {
		var r34 [32]uint64
		for i := range v34 {
			item, err := func() (uint64, error) { return v34[i], nil }()
			if err != nil {
				return r34, err
			}
			r34[i] = item
		}
		return r34, nil
	}(v.StartX)
	if err != nil {
		return r, err
	}
	r.startPC, err = func() (uint64, error) { return v.StartPC, nil }()
	if err != nil {
		return r, err
	}
	r.stopped, err = func() (bool, error) { return v.Stopped, nil }()
	if err != nil {
		return r, err
	}
	r.stopReason, err = func() (ThreadStopReason, error) { return v.StopReason, nil }()
	if err != nil {
		return r, err
	}
	r.started, err = func() (bool, error) { return v.Started, nil }()
	if err != nil {
		return r, err
	}
	r.pendingWake, err = func() (bool, error) { return v.PendingWake, nil }()
	if err != nil {
		return r, err
	}
	r.fault, err = decodeCheckpointFault(v.Fault, 0)
	if err != nil {
		return r, err
	}
	return r, nil
}
func SaveCheckpointThread(g checkpointgraph.Encoder, v *Thread) (int, error) {
	if v == nil {
		return 0, nil
	}
	return g.SaveNode("dpa.Thread", v, func() (json.RawMessage, error) {
		data, err := EncodeCheckpointThread(g, *v)
		if err != nil {
			return nil, err
		}
		return json.Marshal(data)
	})
}
func LoadCheckpointThread(g checkpointgraph.Decoder, id int) (*Thread, error) {
	if id == 0 {
		return nil, nil
	}
	p := new(Thread)
	result, err := g.LoadNode("dpa.Thread", id, p, func(data json.RawMessage) error {
		var state CheckpointThread
		if err := checkpointjson.DecodeBounded(data, &state, checkpointjson.ExpandedLimit); err != nil {
			return err
		}
		value, err := DecodeCheckpointThread(g, state)
		if err != nil {
			return err
		}
		*p = value
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result.(*Thread), nil
}

type CheckpointConfiguredBackend struct {
	Backend             int    `json:"backend"`
	ExtensionGeneration uint64 `json:"extensionGeneration"`
}

func EncodeCheckpointConfiguredBackend(g checkpointgraph.Encoder, v configuredBackend) (CheckpointConfiguredBackend, error) {
	var r CheckpointConfiguredBackend
	var err error
	r.Backend, err = g.SaveCapability("dpa.Outbox", v.backend)
	if err != nil {
		return r, err
	}
	r.ExtensionGeneration, err = func() (uint64, error) { return v.extensionGeneration, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func DecodeCheckpointConfiguredBackend(g checkpointgraph.Decoder, v CheckpointConfiguredBackend) (configuredBackend, error) {
	var r configuredBackend
	var err error
	r.backend, err = decodeCheckpointOutbox(g, v.Backend)
	if err != nil {
		return r, err
	}
	r.extensionGeneration, err = func() (uint64, error) { return v.ExtensionGeneration, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func SaveCheckpointConfiguredBackend(g checkpointgraph.Encoder, v *configuredBackend) (int, error) {
	if v == nil {
		return 0, nil
	}
	return g.SaveNode("dpa.configuredBackend", v, func() (json.RawMessage, error) {
		data, err := EncodeCheckpointConfiguredBackend(g, *v)
		if err != nil {
			return nil, err
		}
		return json.Marshal(data)
	})
}
func LoadCheckpointConfiguredBackend(g checkpointgraph.Decoder, id int) (*configuredBackend, error) {
	if id == 0 {
		return nil, nil
	}
	p := new(configuredBackend)
	result, err := g.LoadNode("dpa.configuredBackend", id, p, func(data json.RawMessage) error {
		var state CheckpointConfiguredBackend
		if err := checkpointjson.DecodeBounded(data, &state, checkpointjson.ExpandedLimit); err != nil {
			return err
		}
		value, err := DecodeCheckpointConfiguredBackend(g, state)
		if err != nil {
			return err
		}
		*p = value
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result.(*configuredBackend), nil
}

type CheckpointHeapBinding struct {
	WireID    uint32 `json:"wireID"`
	DumemID   uint32 `json:"dumemID"`
	Base      uint64 `json:"base"`
	Size      uint64 `json:"size"`
	PageShift uint   `json:"pageShift"`
}

func EncodeCheckpointHeapBinding(g checkpointgraph.Encoder, v heapBinding) (CheckpointHeapBinding, error) {
	var r CheckpointHeapBinding
	var err error
	r.WireID, err = func() (uint32, error) { return v.wireID, nil }()
	if err != nil {
		return r, err
	}
	r.DumemID, err = func() (uint32, error) { return v.dumemID, nil }()
	if err != nil {
		return r, err
	}
	r.Base, err = func() (uint64, error) { return v.base, nil }()
	if err != nil {
		return r, err
	}
	r.Size, err = func() (uint64, error) { return v.size, nil }()
	if err != nil {
		return r, err
	}
	r.PageShift, err = func() (uint, error) { return v.pageShift, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func DecodeCheckpointHeapBinding(g checkpointgraph.Decoder, v CheckpointHeapBinding) (heapBinding, error) {
	var r heapBinding
	var err error
	r.wireID, err = func() (uint32, error) { return v.WireID, nil }()
	if err != nil {
		return r, err
	}
	r.dumemID, err = func() (uint32, error) { return v.DumemID, nil }()
	if err != nil {
		return r, err
	}
	r.base, err = func() (uint64, error) { return v.Base, nil }()
	if err != nil {
		return r, err
	}
	r.size, err = func() (uint64, error) { return v.Size, nil }()
	if err != nil {
		return r, err
	}
	r.pageShift, err = func() (uint, error) { return v.PageShift, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func SaveCheckpointHeapBinding(g checkpointgraph.Encoder, v *heapBinding) (int, error) {
	if v == nil {
		return 0, nil
	}
	return g.SaveNode("dpa.heapBinding", v, func() (json.RawMessage, error) {
		data, err := EncodeCheckpointHeapBinding(g, *v)
		if err != nil {
			return nil, err
		}
		return json.Marshal(data)
	})
}
func LoadCheckpointHeapBinding(g checkpointgraph.Decoder, id int) (*heapBinding, error) {
	if id == 0 {
		return nil, nil
	}
	p := new(heapBinding)
	result, err := g.LoadNode("dpa.heapBinding", id, p, func(data json.RawMessage) error {
		var state CheckpointHeapBinding
		if err := checkpointjson.DecodeBounded(data, &state, checkpointjson.ExpandedLimit); err != nil {
			return err
		}
		value, err := DecodeCheckpointHeapBinding(g, state)
		if err != nil {
			return err
		}
		*p = value
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result.(*heapBinding), nil
}

type CheckpointMemoryObject struct {
	Owner   uint16 `json:"owner"`
	Process Handle `json:"process"`
	Address uint64 `json:"address"`
	Size    uint64 `json:"size"`
}

func EncodeCheckpointMemoryObject(g checkpointgraph.Encoder, v memoryObject) (CheckpointMemoryObject, error) {
	var r CheckpointMemoryObject
	var err error
	r.Owner, err = func() (uint16, error) { return v.owner, nil }()
	if err != nil {
		return r, err
	}
	r.Process, err = func() (Handle, error) { return v.process, nil }()
	if err != nil {
		return r, err
	}
	r.Address, err = func() (uint64, error) { return v.address, nil }()
	if err != nil {
		return r, err
	}
	r.Size, err = func() (uint64, error) { return v.size, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func DecodeCheckpointMemoryObject(g checkpointgraph.Decoder, v CheckpointMemoryObject) (memoryObject, error) {
	var r memoryObject
	var err error
	r.owner, err = func() (uint16, error) { return v.Owner, nil }()
	if err != nil {
		return r, err
	}
	r.process, err = func() (Handle, error) { return v.Process, nil }()
	if err != nil {
		return r, err
	}
	r.address, err = func() (uint64, error) { return v.Address, nil }()
	if err != nil {
		return r, err
	}
	r.size, err = func() (uint64, error) { return v.Size, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func SaveCheckpointMemoryObject(g checkpointgraph.Encoder, v *memoryObject) (int, error) {
	if v == nil {
		return 0, nil
	}
	return g.SaveNode("dpa.memoryObject", v, func() (json.RawMessage, error) {
		data, err := EncodeCheckpointMemoryObject(g, *v)
		if err != nil {
			return nil, err
		}
		return json.Marshal(data)
	})
}
func LoadCheckpointMemoryObject(g checkpointgraph.Decoder, id int) (*memoryObject, error) {
	if id == 0 {
		return nil, nil
	}
	p := new(memoryObject)
	result, err := g.LoadNode("dpa.memoryObject", id, p, func(data json.RawMessage) error {
		var state CheckpointMemoryObject
		if err := checkpointjson.DecodeBounded(data, &state, checkpointjson.ExpandedLimit); err != nil {
			return err
		}
		value, err := DecodeCheckpointMemoryObject(g, state)
		if err != nil {
			return err
		}
		*p = value
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result.(*memoryObject), nil
}

type CheckpointOutboxConfiguration struct {
	Uar        uint32 `json:"uar"`
	Generation uint64 `json:"generation"`
	Backends   []struct {
		Key   uint16
		Value CheckpointConfiguredBackend
	} `json:"backends"`
}

func EncodeCheckpointOutboxConfiguration(g checkpointgraph.Encoder, v outboxConfiguration) (CheckpointOutboxConfiguration, error) {
	var r CheckpointOutboxConfiguration
	var err error
	r.Uar, err = func() (uint32, error) { return v.uar, nil }()
	if err != nil {
		return r, err
	}
	r.Generation, err = func() (uint64, error) { return v.generation, nil }()
	if err != nil {
		return r, err
	}
	r.Backends, err = func(v35 map[uint16]configuredBackend) ([]struct {
		Key   uint16
		Value CheckpointConfiguredBackend
	}, error) {
		if v35 == nil {
			return nil, nil
		}
		r35 := make([]struct {
			Key   uint16
			Value CheckpointConfiguredBackend
		}, 0, len(v35))
		for key, value := range v35 {
			k, err := func() (uint16, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := EncodeCheckpointConfiguredBackend(g, value)
			if err != nil {
				return nil, err
			}
			r35 = append(r35, struct {
				Key   uint16
				Value CheckpointConfiguredBackend
			}{k, val})
		}
		return r35, nil
	}(v.backends)
	if err != nil {
		return r, err
	}
	return r, nil
}
func DecodeCheckpointOutboxConfiguration(g checkpointgraph.Decoder, v CheckpointOutboxConfiguration) (outboxConfiguration, error) {
	var r outboxConfiguration
	var err error
	r.uar, err = func() (uint32, error) { return v.Uar, nil }()
	if err != nil {
		return r, err
	}
	r.generation, err = func() (uint64, error) { return v.Generation, nil }()
	if err != nil {
		return r, err
	}
	r.backends, err = func(v36 []struct {
		Key   uint16
		Value CheckpointConfiguredBackend
	}) (map[uint16]configuredBackend, error) {
		if v36 == nil {
			return nil, nil
		}
		r36 := make(map[uint16]configuredBackend, len(v36))
		for _, pair := range v36 {
			key, err := func() (uint16, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := DecodeCheckpointConfiguredBackend(g, pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r36[key]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r36[key] = value
		}
		return r36, nil
	}(v.Backends)
	if err != nil {
		return r, err
	}
	return r, nil
}
func SaveCheckpointOutboxConfiguration(g checkpointgraph.Encoder, v *outboxConfiguration) (int, error) {
	if v == nil {
		return 0, nil
	}
	return g.SaveNode("dpa.outboxConfiguration", v, func() (json.RawMessage, error) {
		data, err := EncodeCheckpointOutboxConfiguration(g, *v)
		if err != nil {
			return nil, err
		}
		return json.Marshal(data)
	})
}
func LoadCheckpointOutboxConfiguration(g checkpointgraph.Decoder, id int) (*outboxConfiguration, error) {
	if id == 0 {
		return nil, nil
	}
	p := new(outboxConfiguration)
	result, err := g.LoadNode("dpa.outboxConfiguration", id, p, func(data json.RawMessage) error {
		var state CheckpointOutboxConfiguration
		if err := checkpointjson.DecodeBounded(data, &state, checkpointjson.ExpandedLimit); err != nil {
			return err
		}
		value, err := DecodeCheckpointOutboxConfiguration(g, state)
		if err != nil {
			return err
		}
		*p = value
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result.(*outboxConfiguration), nil
}

type CheckpointOutboxSelection struct {
	Id         uint16 `json:"id"`
	Generation uint64 `json:"generation"`
	Selected   bool   `json:"selected"`
}

func EncodeCheckpointOutboxSelection(g checkpointgraph.Encoder, v outboxSelection) (CheckpointOutboxSelection, error) {
	var r CheckpointOutboxSelection
	var err error
	r.Id, err = func() (uint16, error) { return v.id, nil }()
	if err != nil {
		return r, err
	}
	r.Generation, err = func() (uint64, error) { return v.generation, nil }()
	if err != nil {
		return r, err
	}
	r.Selected, err = func() (bool, error) { return v.selected, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func DecodeCheckpointOutboxSelection(g checkpointgraph.Decoder, v CheckpointOutboxSelection) (outboxSelection, error) {
	var r outboxSelection
	var err error
	r.id, err = func() (uint16, error) { return v.Id, nil }()
	if err != nil {
		return r, err
	}
	r.generation, err = func() (uint64, error) { return v.Generation, nil }()
	if err != nil {
		return r, err
	}
	r.selected, err = func() (bool, error) { return v.Selected, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func SaveCheckpointOutboxSelection(g checkpointgraph.Encoder, v *outboxSelection) (int, error) {
	if v == nil {
		return 0, nil
	}
	return g.SaveNode("dpa.outboxSelection", v, func() (json.RawMessage, error) {
		data, err := EncodeCheckpointOutboxSelection(g, *v)
		if err != nil {
			return nil, err
		}
		return json.Marshal(data)
	})
}
func LoadCheckpointOutboxSelection(g checkpointgraph.Decoder, id int) (*outboxSelection, error) {
	if id == 0 {
		return nil, nil
	}
	p := new(outboxSelection)
	result, err := g.LoadNode("dpa.outboxSelection", id, p, func(data json.RawMessage) error {
		var state CheckpointOutboxSelection
		if err := checkpointjson.DecodeBounded(data, &state, checkpointjson.ExpandedLimit); err != nil {
			return err
		}
		value, err := DecodeCheckpointOutboxSelection(g, state)
		if err != nil {
			return err
		}
		*p = value
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result.(*outboxSelection), nil
}

type CheckpointPccPriorityQueues struct {
	Meta  uint64   `json:"meta"`
	Sq    uint64   `json:"sq"`
	Cq    uint64   `json:"cq"`
	Next  []uint32 `json:"next"`
	Apply bool     `json:"apply"`
}

func EncodeCheckpointPccPriorityQueues(g checkpointgraph.Encoder, v pccPriorityQueues) (CheckpointPccPriorityQueues, error) {
	var r CheckpointPccPriorityQueues
	var err error
	r.Meta, err = func() (uint64, error) { return v.meta, nil }()
	if err != nil {
		return r, err
	}
	r.Sq, err = func() (uint64, error) { return v.sq, nil }()
	if err != nil {
		return r, err
	}
	r.Cq, err = func() (uint64, error) { return v.cq, nil }()
	if err != nil {
		return r, err
	}
	r.Next, err = func(v37 []uint32) ([]uint32, error) {
		if v37 == nil {
			return nil, nil
		}
		r37 := make([]uint32, len(v37))
		for i := range v37 {
			item, err := func() (uint32, error) { return v37[i], nil }()
			if err != nil {
				return r37, err
			}
			r37[i] = item
		}
		return r37, nil
	}(v.next)
	if err != nil {
		return r, err
	}
	r.Apply, err = func() (bool, error) { return v.apply != nil, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func DecodeCheckpointPccPriorityQueues(g checkpointgraph.Decoder, v CheckpointPccPriorityQueues) (pccPriorityQueues, error) {
	var r pccPriorityQueues
	var err error
	r.meta, err = func() (uint64, error) { return v.Meta, nil }()
	if err != nil {
		return r, err
	}
	r.sq, err = func() (uint64, error) { return v.Sq, nil }()
	if err != nil {
		return r, err
	}
	r.cq, err = func() (uint64, error) { return v.Cq, nil }()
	if err != nil {
		return r, err
	}
	r.next, err = func(v38 []uint32) ([]uint32, error) {
		if v38 == nil {
			return nil, nil
		}
		r38 := make([]uint32, len(v38))
		for i := range v38 {
			item, err := func() (uint32, error) { return v38[i], nil }()
			if err != nil {
				return r38, err
			}
			r38[i] = item
		}
		return r38, nil
	}(v.Next)
	if err != nil {
		return r, err
	}
	r.apply, err = checkpointPriorityMarker(v.Apply)
	if err != nil {
		return r, err
	}
	return r, nil
}
func SaveCheckpointPccPriorityQueues(g checkpointgraph.Encoder, v *pccPriorityQueues) (int, error) {
	if v == nil {
		return 0, nil
	}
	return g.SaveNode("dpa.pccPriorityQueues", v, func() (json.RawMessage, error) {
		data, err := EncodeCheckpointPccPriorityQueues(g, *v)
		if err != nil {
			return nil, err
		}
		return json.Marshal(data)
	})
}
func LoadCheckpointPccPriorityQueues(g checkpointgraph.Decoder, id int) (*pccPriorityQueues, error) {
	if id == 0 {
		return nil, nil
	}
	p := new(pccPriorityQueues)
	result, err := g.LoadNode("dpa.pccPriorityQueues", id, p, func(data json.RawMessage) error {
		var state CheckpointPccPriorityQueues
		if err := checkpointjson.DecodeBounded(data, &state, checkpointjson.ExpandedLimit); err != nil {
			return err
		}
		value, err := DecodeCheckpointPccPriorityQueues(g, state)
		if err != nil {
			return err
		}
		*p = value
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result.(*pccPriorityQueues), nil
}

type CheckpointPccProbe struct {
	Flow          uint64    `json:"flow"`
	Queued        time.Time `json:"queued"`
	Sent          time.Time `json:"sent"`
	SentTimestamp uint32    `json:"sentTimestamp"`
	Result        int       `json:"result"`
}

func EncodeCheckpointPccProbe(g checkpointgraph.Encoder, v pccProbe) (CheckpointPccProbe, error) {
	var r CheckpointPccProbe
	var err error
	r.Flow, err = func() (uint64, error) { return v.flow, nil }()
	if err != nil {
		return r, err
	}
	r.Queued, err = func() (time.Time, error) { return checkpointgraph.Timestamp(v.queued, g.TimeBase()), nil }()
	if err != nil {
		return r, err
	}
	r.Sent, err = func() (time.Time, error) { return checkpointgraph.Timestamp(v.sent, g.TimeBase()), nil }()
	if err != nil {
		return r, err
	}
	r.SentTimestamp, err = func() (uint32, error) { return v.sentTimestamp, nil }()
	if err != nil {
		return r, err
	}
	r.Result, err = SaveCheckpointPCCProbeResult(g, v.result)
	if err != nil {
		return r, err
	}
	return r, nil
}
func DecodeCheckpointPccProbe(g checkpointgraph.Decoder, v CheckpointPccProbe) (pccProbe, error) {
	var r pccProbe
	var err error
	r.flow, err = func() (uint64, error) { return v.Flow, nil }()
	if err != nil {
		return r, err
	}
	r.queued, err = func() (time.Time, error) { return v.Queued, nil }()
	if err != nil {
		return r, err
	}
	r.sent, err = func() (time.Time, error) { return v.Sent, nil }()
	if err != nil {
		return r, err
	}
	r.sentTimestamp, err = func() (uint32, error) { return v.SentTimestamp, nil }()
	if err != nil {
		return r, err
	}
	r.result, err = LoadCheckpointPCCProbeResult(g, v.Result)
	if err != nil {
		return r, err
	}
	return r, nil
}
func SaveCheckpointPccProbe(g checkpointgraph.Encoder, v *pccProbe) (int, error) {
	if v == nil {
		return 0, nil
	}
	return g.SaveNode("dpa.pccProbe", v, func() (json.RawMessage, error) {
		data, err := EncodeCheckpointPccProbe(g, *v)
		if err != nil {
			return nil, err
		}
		return json.Marshal(data)
	})
}
func LoadCheckpointPccProbe(g checkpointgraph.Decoder, id int) (*pccProbe, error) {
	if id == 0 {
		return nil, nil
	}
	p := new(pccProbe)
	result, err := g.LoadNode("dpa.pccProbe", id, p, func(data json.RawMessage) error {
		var state CheckpointPccProbe
		if err := checkpointjson.DecodeBounded(data, &state, checkpointjson.ExpandedLimit); err != nil {
			return err
		}
		value, err := DecodeCheckpointPccProbe(g, state)
		if err != nil {
			return err
		}
		*p = value
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result.(*pccProbe), nil
}

type CheckpointPccTable struct {
	Priority int    `json:"priority"`
	Capacity int    `json:"capacity"`
	Base     uint64 `json:"base"`
	Hint     uint64 `json:"hint"`
	Hints    []struct {
		Key   uint32
		Value uint32
	} `json:"hints"`
}

func EncodeCheckpointPccTable(g checkpointgraph.Encoder, v pccTable) (CheckpointPccTable, error) {
	var r CheckpointPccTable
	var err error
	r.Priority, err = SaveCheckpointPccPriorityQueues(g, v.priority)
	if err != nil {
		return r, err
	}
	r.Capacity, err = func() (int, error) { return v.capacity, nil }()
	if err != nil {
		return r, err
	}
	r.Base, err = func() (uint64, error) { return v.base, nil }()
	if err != nil {
		return r, err
	}
	r.Hint, err = func() (uint64, error) { return v.hint, nil }()
	if err != nil {
		return r, err
	}
	r.Hints, err = func(v39 map[uint32]uint32) ([]struct {
		Key   uint32
		Value uint32
	}, error) {
		if v39 == nil {
			return nil, nil
		}
		r39 := make([]struct {
			Key   uint32
			Value uint32
		}, 0, len(v39))
		for key, value := range v39 {
			k, err := func() (uint32, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := func() (uint32, error) { return value, nil }()
			if err != nil {
				return nil, err
			}
			r39 = append(r39, struct {
				Key   uint32
				Value uint32
			}{k, val})
		}
		return r39, nil
	}(v.hints)
	if err != nil {
		return r, err
	}
	return r, nil
}
func DecodeCheckpointPccTable(g checkpointgraph.Decoder, v CheckpointPccTable) (pccTable, error) {
	var r pccTable
	var err error
	r.priority, err = LoadCheckpointPccPriorityQueues(g, v.Priority)
	if err != nil {
		return r, err
	}
	r.capacity, err = func() (int, error) { return v.Capacity, nil }()
	if err != nil {
		return r, err
	}
	r.base, err = func() (uint64, error) { return v.Base, nil }()
	if err != nil {
		return r, err
	}
	r.hint, err = func() (uint64, error) { return v.Hint, nil }()
	if err != nil {
		return r, err
	}
	r.hints, err = func(v40 []struct {
		Key   uint32
		Value uint32
	}) (map[uint32]uint32, error) {
		if v40 == nil {
			return nil, nil
		}
		r40 := make(map[uint32]uint32, len(v40))
		for _, pair := range v40 {
			key, err := func() (uint32, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := func() (uint32, error) { return pair.Value, nil }()
			if err != nil {
				return nil, err
			}
			if _, exists := r40[key]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r40[key] = value
		}
		return r40, nil
	}(v.Hints)
	if err != nil {
		return r, err
	}
	return r, nil
}
func SaveCheckpointPccTable(g checkpointgraph.Encoder, v *pccTable) (int, error) {
	if v == nil {
		return 0, nil
	}
	return g.SaveNode("dpa.pccTable", v, func() (json.RawMessage, error) {
		data, err := EncodeCheckpointPccTable(g, *v)
		if err != nil {
			return nil, err
		}
		return json.Marshal(data)
	})
}
func LoadCheckpointPccTable(g checkpointgraph.Decoder, id int) (*pccTable, error) {
	if id == 0 {
		return nil, nil
	}
	p := new(pccTable)
	result, err := g.LoadNode("dpa.pccTable", id, p, func(data json.RawMessage) error {
		var state CheckpointPccTable
		if err := checkpointjson.DecodeBounded(data, &state, checkpointjson.ExpandedLimit); err != nil {
			return err
		}
		value, err := DecodeCheckpointPccTable(g, state)
		if err != nil {
			return err
		}
		*p = value
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result.(*pccTable), nil
}

type CheckpointProcess struct {
	PccTable   int    `json:"pccTable"`
	TimeSource bool   `json:"timeSource"`
	CodeBase   uint64 `json:"codeBase"`
	HasImage   bool   `json:"hasImage"`
	Uars       []struct {
		Key   uint32
		Value bool
	} `json:"uars"`
	Outboxes []struct {
		Key   uint16
		Value CheckpointOutboxConfiguration
	} `json:"outboxes"`
	DefaultOutbox CheckpointOutboxSelection `json:"defaultOutbox"`
	Threads       []struct {
		Key   int
		Value bool
	} `json:"threads"`
	Owner      uint16 `json:"owner"`
	Memory     int    `json:"memory"`
	Entry      uint64 `json:"entry"`
	Extensions []struct {
		Key   uint16
		Value CheckpointUarBinding
	} `json:"extensions"`
	Windows []struct {
		Key   uint16
		Value CheckpointWindowBinding
	} `json:"windows"`
	DefaultWindow CheckpointWindowSelection `json:"defaultWindow"`
	Exited        bool                      `json:"exited"`
	Status        byte                      `json:"status"`
	Heap          int                       `json:"heap"`
}

func EncodeCheckpointProcess(g checkpointgraph.Encoder, v process) (CheckpointProcess, error) {
	var r CheckpointProcess
	var err error
	r.PccTable, err = SaveCheckpointPccTable(g, v.pccTable)
	if err != nil {
		return r, err
	}
	r.TimeSource, err = func() (bool, error) { return v.timeSource != nil, nil }()
	if err != nil {
		return r, err
	}
	r.CodeBase, err = func() (uint64, error) { return v.codeBase, nil }()
	if err != nil {
		return r, err
	}
	r.HasImage, err = func() (bool, error) { return v.hasImage, nil }()
	if err != nil {
		return r, err
	}
	r.Uars, err = func(v41 map[uint32]bool) ([]struct {
		Key   uint32
		Value bool
	}, error) {
		if v41 == nil {
			return nil, nil
		}
		r41 := make([]struct {
			Key   uint32
			Value bool
		}, 0, len(v41))
		for key, value := range v41 {
			k, err := func() (uint32, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := func() (bool, error) { return value, nil }()
			if err != nil {
				return nil, err
			}
			r41 = append(r41, struct {
				Key   uint32
				Value bool
			}{k, val})
		}
		return r41, nil
	}(v.uars)
	if err != nil {
		return r, err
	}
	r.Outboxes, err = func(v42 map[uint16]outboxConfiguration) ([]struct {
		Key   uint16
		Value CheckpointOutboxConfiguration
	}, error) {
		if v42 == nil {
			return nil, nil
		}
		r42 := make([]struct {
			Key   uint16
			Value CheckpointOutboxConfiguration
		}, 0, len(v42))
		for key, value := range v42 {
			k, err := func() (uint16, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := EncodeCheckpointOutboxConfiguration(g, value)
			if err != nil {
				return nil, err
			}
			r42 = append(r42, struct {
				Key   uint16
				Value CheckpointOutboxConfiguration
			}{k, val})
		}
		return r42, nil
	}(v.outboxes)
	if err != nil {
		return r, err
	}
	r.DefaultOutbox, err = EncodeCheckpointOutboxSelection(g, v.defaultOutbox)
	if err != nil {
		return r, err
	}
	r.Threads, err = func(v43 map[*threadAllocation]bool) ([]struct {
		Key   int
		Value bool
	}, error) {
		if v43 == nil {
			return nil, nil
		}
		r43 := make([]struct {
			Key   int
			Value bool
		}, 0, len(v43))
		for key, value := range v43 {
			k, err := SaveCheckpointThreadAllocation(g, key)
			if err != nil {
				return nil, err
			}
			val, err := func() (bool, error) { return value, nil }()
			if err != nil {
				return nil, err
			}
			r43 = append(r43, struct {
				Key   int
				Value bool
			}{k, val})
		}
		return r43, nil
	}(v.threads)
	if err != nil {
		return r, err
	}
	r.Owner, err = func() (uint16, error) { return v.owner, nil }()
	if err != nil {
		return r, err
	}
	r.Memory, err = SaveCheckpointSpace(g, v.memory)
	if err != nil {
		return r, err
	}
	r.Entry, err = func() (uint64, error) { return v.entry, nil }()
	if err != nil {
		return r, err
	}
	r.Extensions, err = func(v44 map[uint16]uarBinding) ([]struct {
		Key   uint16
		Value CheckpointUarBinding
	}, error) {
		if v44 == nil {
			return nil, nil
		}
		r44 := make([]struct {
			Key   uint16
			Value CheckpointUarBinding
		}, 0, len(v44))
		for key, value := range v44 {
			k, err := func() (uint16, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := EncodeCheckpointUarBinding(g, value)
			if err != nil {
				return nil, err
			}
			r44 = append(r44, struct {
				Key   uint16
				Value CheckpointUarBinding
			}{k, val})
		}
		return r44, nil
	}(v.extensions)
	if err != nil {
		return r, err
	}
	r.Windows, err = func(v45 map[uint16]windowBinding) ([]struct {
		Key   uint16
		Value CheckpointWindowBinding
	}, error) {
		if v45 == nil {
			return nil, nil
		}
		r45 := make([]struct {
			Key   uint16
			Value CheckpointWindowBinding
		}, 0, len(v45))
		for key, value := range v45 {
			k, err := func() (uint16, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := EncodeCheckpointWindowBinding(g, value)
			if err != nil {
				return nil, err
			}
			r45 = append(r45, struct {
				Key   uint16
				Value CheckpointWindowBinding
			}{k, val})
		}
		return r45, nil
	}(v.windows)
	if err != nil {
		return r, err
	}
	r.DefaultWindow, err = EncodeCheckpointWindowSelection(g, v.defaultWindow)
	if err != nil {
		return r, err
	}
	r.Exited, err = func() (bool, error) { return v.exited, nil }()
	if err != nil {
		return r, err
	}
	r.Status, err = func() (byte, error) { return v.status, nil }()
	if err != nil {
		return r, err
	}
	r.Heap, err = SaveCheckpointHeapBinding(g, v.heap)
	if err != nil {
		return r, err
	}
	return r, nil
}
func DecodeCheckpointProcess(g checkpointgraph.Decoder, v CheckpointProcess) (process, error) {
	var r process
	var err error
	r.pccTable, err = LoadCheckpointPccTable(g, v.PccTable)
	if err != nil {
		return r, err
	}
	r.timeSource, err = checkpointClockMarker(v.TimeSource)
	if err != nil {
		return r, err
	}
	r.codeBase, err = func() (uint64, error) { return v.CodeBase, nil }()
	if err != nil {
		return r, err
	}
	r.hasImage, err = func() (bool, error) { return v.HasImage, nil }()
	if err != nil {
		return r, err
	}
	r.uars, err = func(v46 []struct {
		Key   uint32
		Value bool
	}) (map[uint32]bool, error) {
		if v46 == nil {
			return nil, nil
		}
		r46 := make(map[uint32]bool, len(v46))
		for _, pair := range v46 {
			key, err := func() (uint32, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := func() (bool, error) { return pair.Value, nil }()
			if err != nil {
				return nil, err
			}
			if _, exists := r46[key]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r46[key] = value
		}
		return r46, nil
	}(v.Uars)
	if err != nil {
		return r, err
	}
	r.outboxes, err = func(v47 []struct {
		Key   uint16
		Value CheckpointOutboxConfiguration
	}) (map[uint16]outboxConfiguration, error) {
		if v47 == nil {
			return nil, nil
		}
		r47 := make(map[uint16]outboxConfiguration, len(v47))
		for _, pair := range v47 {
			key, err := func() (uint16, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := DecodeCheckpointOutboxConfiguration(g, pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r47[key]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r47[key] = value
		}
		return r47, nil
	}(v.Outboxes)
	if err != nil {
		return r, err
	}
	r.defaultOutbox, err = DecodeCheckpointOutboxSelection(g, v.DefaultOutbox)
	if err != nil {
		return r, err
	}
	r.threads, err = func(v48 []struct {
		Key   int
		Value bool
	}) (map[*threadAllocation]bool, error) {
		if v48 == nil {
			return nil, nil
		}
		r48 := make(map[*threadAllocation]bool, len(v48))
		for _, pair := range v48 {
			key, err := LoadCheckpointThreadAllocation(g, pair.Key)
			if err != nil {
				return nil, err
			}
			value, err := func() (bool, error) { return pair.Value, nil }()
			if err != nil {
				return nil, err
			}
			if _, exists := r48[key]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r48[key] = value
		}
		return r48, nil
	}(v.Threads)
	if err != nil {
		return r, err
	}
	r.owner, err = func() (uint16, error) { return v.Owner, nil }()
	if err != nil {
		return r, err
	}
	r.memory, err = LoadCheckpointSpace(g, v.Memory)
	if err != nil {
		return r, err
	}
	r.entry, err = func() (uint64, error) { return v.Entry, nil }()
	if err != nil {
		return r, err
	}
	r.extensions, err = func(v49 []struct {
		Key   uint16
		Value CheckpointUarBinding
	}) (map[uint16]uarBinding, error) {
		if v49 == nil {
			return nil, nil
		}
		r49 := make(map[uint16]uarBinding, len(v49))
		for _, pair := range v49 {
			key, err := func() (uint16, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := DecodeCheckpointUarBinding(g, pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r49[key]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r49[key] = value
		}
		return r49, nil
	}(v.Extensions)
	if err != nil {
		return r, err
	}
	r.windows, err = func(v50 []struct {
		Key   uint16
		Value CheckpointWindowBinding
	}) (map[uint16]windowBinding, error) {
		if v50 == nil {
			return nil, nil
		}
		r50 := make(map[uint16]windowBinding, len(v50))
		for _, pair := range v50 {
			key, err := func() (uint16, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := DecodeCheckpointWindowBinding(g, pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r50[key]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r50[key] = value
		}
		return r50, nil
	}(v.Windows)
	if err != nil {
		return r, err
	}
	r.defaultWindow, err = DecodeCheckpointWindowSelection(g, v.DefaultWindow)
	if err != nil {
		return r, err
	}
	r.exited, err = func() (bool, error) { return v.Exited, nil }()
	if err != nil {
		return r, err
	}
	r.status, err = func() (byte, error) { return v.Status, nil }()
	if err != nil {
		return r, err
	}
	r.heap, err = LoadCheckpointHeapBinding(g, v.Heap)
	if err != nil {
		return r, err
	}
	return r, nil
}
func SaveCheckpointProcess(g checkpointgraph.Encoder, v *process) (int, error) {
	if v == nil {
		return 0, nil
	}
	return g.SaveNode("dpa.process", v, func() (json.RawMessage, error) {
		data, err := EncodeCheckpointProcess(g, *v)
		if err != nil {
			return nil, err
		}
		return json.Marshal(data)
	})
}
func LoadCheckpointProcess(g checkpointgraph.Decoder, id int) (*process, error) {
	if id == 0 {
		return nil, nil
	}
	p := new(process)
	result, err := g.LoadNode("dpa.process", id, p, func(data json.RawMessage) error {
		var state CheckpointProcess
		if err := checkpointjson.DecodeBounded(data, &state, checkpointjson.ExpandedLimit); err != nil {
			return err
		}
		value, err := DecodeCheckpointProcess(g, state)
		if err != nil {
			return err
		}
		*p = value
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result.(*process), nil
}

type CheckpointRegion struct {
	Base       uint64     `json:"base"`
	Data       []byte     `json:"data"`
	Permission Permission `json:"permission"`
}

func EncodeCheckpointRegion(g checkpointgraph.Encoder, v region) (CheckpointRegion, error) {
	var r CheckpointRegion
	var err error
	r.Base, err = func() (uint64, error) { return v.base, nil }()
	if err != nil {
		return r, err
	}
	r.Data, err = func(v51 []byte) ([]byte, error) {
		if v51 == nil {
			return nil, nil
		}
		r51 := make([]byte, len(v51))
		for i := range v51 {
			item, err := func() (byte, error) { return v51[i], nil }()
			if err != nil {
				return r51, err
			}
			r51[i] = item
		}
		return r51, nil
	}(v.data)
	if err != nil {
		return r, err
	}
	r.Permission, err = func() (Permission, error) { return v.permission, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func DecodeCheckpointRegion(g checkpointgraph.Decoder, v CheckpointRegion) (region, error) {
	var r region
	var err error
	r.base, err = func() (uint64, error) { return v.Base, nil }()
	if err != nil {
		return r, err
	}
	r.data, err = func(v52 []byte) ([]byte, error) {
		if v52 == nil {
			return nil, nil
		}
		r52 := make([]byte, len(v52))
		for i := range v52 {
			item, err := func() (byte, error) { return v52[i], nil }()
			if err != nil {
				return r52, err
			}
			r52[i] = item
		}
		return r52, nil
	}(v.Data)
	if err != nil {
		return r, err
	}
	r.permission, err = func() (Permission, error) { return v.Permission, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func SaveCheckpointRegion(g checkpointgraph.Encoder, v *region) (int, error) {
	if v == nil {
		return 0, nil
	}
	return g.SaveNode("dpa.region", v, func() (json.RawMessage, error) {
		data, err := EncodeCheckpointRegion(g, *v)
		if err != nil {
			return nil, err
		}
		return json.Marshal(data)
	})
}
func LoadCheckpointRegion(g checkpointgraph.Decoder, id int) (*region, error) {
	if id == 0 {
		return nil, nil
	}
	p := new(region)
	result, err := g.LoadNode("dpa.region", id, p, func(data json.RawMessage) error {
		var state CheckpointRegion
		if err := checkpointjson.DecodeBounded(data, &state, checkpointjson.ExpandedLimit); err != nil {
			return err
		}
		value, err := DecodeCheckpointRegion(g, state)
		if err != nil {
			return err
		}
		*p = value
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result.(*region), nil
}

type CheckpointThreadAllocation struct {
	Base          uint64 `json:"base"`
	Context       uint64 `json:"context"`
	Closed        bool   `json:"closed"`
	AffinityType  byte   `json:"affinityType"`
	ExecutionUnit uint16 `json:"executionUnit"`
}

func EncodeCheckpointThreadAllocation(g checkpointgraph.Encoder, v threadAllocation) (CheckpointThreadAllocation, error) {
	var r CheckpointThreadAllocation
	var err error
	r.Base, err = func() (uint64, error) { return v.base, nil }()
	if err != nil {
		return r, err
	}
	r.Context, err = func() (uint64, error) { return v.context, nil }()
	if err != nil {
		return r, err
	}
	r.Closed, err = func() (bool, error) { return v.closed, nil }()
	if err != nil {
		return r, err
	}
	r.AffinityType, err = func() (byte, error) { return v.affinityType, nil }()
	if err != nil {
		return r, err
	}
	r.ExecutionUnit, err = func() (uint16, error) { return v.executionUnit, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func DecodeCheckpointThreadAllocation(g checkpointgraph.Decoder, v CheckpointThreadAllocation) (threadAllocation, error) {
	var r threadAllocation
	var err error
	r.base, err = func() (uint64, error) { return v.Base, nil }()
	if err != nil {
		return r, err
	}
	r.context, err = func() (uint64, error) { return v.Context, nil }()
	if err != nil {
		return r, err
	}
	r.closed, err = func() (bool, error) { return v.Closed, nil }()
	if err != nil {
		return r, err
	}
	r.affinityType, err = func() (byte, error) { return v.AffinityType, nil }()
	if err != nil {
		return r, err
	}
	r.executionUnit, err = func() (uint16, error) { return v.ExecutionUnit, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func SaveCheckpointThreadAllocation(g checkpointgraph.Encoder, v *threadAllocation) (int, error) {
	if v == nil {
		return 0, nil
	}
	return g.SaveNode("dpa.threadAllocation", v, func() (json.RawMessage, error) {
		data, err := EncodeCheckpointThreadAllocation(g, *v)
		if err != nil {
			return nil, err
		}
		return json.Marshal(data)
	})
}
func LoadCheckpointThreadAllocation(g checkpointgraph.Decoder, id int) (*threadAllocation, error) {
	if id == 0 {
		return nil, nil
	}
	p := new(threadAllocation)
	result, err := g.LoadNode("dpa.threadAllocation", id, p, func(data json.RawMessage) error {
		var state CheckpointThreadAllocation
		if err := checkpointjson.DecodeBounded(data, &state, checkpointjson.ExpandedLimit); err != nil {
			return err
		}
		value, err := DecodeCheckpointThreadAllocation(g, state)
		if err != nil {
			return err
		}
		*p = value
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result.(*threadAllocation), nil
}

type CheckpointUarBinding struct {
	Token      uint64 `json:"token"`
	Generation uint64 `json:"generation"`
	Backend    int    `json:"backend"`
}

func EncodeCheckpointUarBinding(g checkpointgraph.Encoder, v uarBinding) (CheckpointUarBinding, error) {
	var r CheckpointUarBinding
	var err error
	r.Token, err = func() (uint64, error) { return v.token, nil }()
	if err != nil {
		return r, err
	}
	r.Generation, err = func() (uint64, error) { return v.generation, nil }()
	if err != nil {
		return r, err
	}
	r.Backend, err = g.SaveCapability("dpa.Outbox", v.backend)
	if err != nil {
		return r, err
	}
	return r, nil
}
func DecodeCheckpointUarBinding(g checkpointgraph.Decoder, v CheckpointUarBinding) (uarBinding, error) {
	var r uarBinding
	var err error
	r.token, err = func() (uint64, error) { return v.Token, nil }()
	if err != nil {
		return r, err
	}
	r.generation, err = func() (uint64, error) { return v.Generation, nil }()
	if err != nil {
		return r, err
	}
	r.backend, err = decodeCheckpointOutbox(g, v.Backend)
	if err != nil {
		return r, err
	}
	return r, nil
}
func SaveCheckpointUarBinding(g checkpointgraph.Encoder, v *uarBinding) (int, error) {
	if v == nil {
		return 0, nil
	}
	return g.SaveNode("dpa.uarBinding", v, func() (json.RawMessage, error) {
		data, err := EncodeCheckpointUarBinding(g, *v)
		if err != nil {
			return nil, err
		}
		return json.Marshal(data)
	})
}
func LoadCheckpointUarBinding(g checkpointgraph.Decoder, id int) (*uarBinding, error) {
	if id == 0 {
		return nil, nil
	}
	p := new(uarBinding)
	result, err := g.LoadNode("dpa.uarBinding", id, p, func(data json.RawMessage) error {
		var state CheckpointUarBinding
		if err := checkpointjson.DecodeBounded(data, &state, checkpointjson.ExpandedLimit); err != nil {
			return err
		}
		value, err := DecodeCheckpointUarBinding(g, state)
		if err != nil {
			return err
		}
		*p = value
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result.(*uarBinding), nil
}

type CheckpointWindowBinding struct {
	Backend    int    `json:"backend"`
	Generation uint64 `json:"generation"`
}

func EncodeCheckpointWindowBinding(g checkpointgraph.Encoder, v windowBinding) (CheckpointWindowBinding, error) {
	var r CheckpointWindowBinding
	var err error
	r.Backend, err = g.SaveCapability("dpa.HostWindow", v.backend)
	if err != nil {
		return r, err
	}
	r.Generation, err = func() (uint64, error) { return v.generation, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func DecodeCheckpointWindowBinding(g checkpointgraph.Decoder, v CheckpointWindowBinding) (windowBinding, error) {
	var r windowBinding
	var err error
	r.backend, err = decodeCheckpointHostWindow(g, v.Backend)
	if err != nil {
		return r, err
	}
	r.generation, err = func() (uint64, error) { return v.Generation, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func SaveCheckpointWindowBinding(g checkpointgraph.Encoder, v *windowBinding) (int, error) {
	if v == nil {
		return 0, nil
	}
	return g.SaveNode("dpa.windowBinding", v, func() (json.RawMessage, error) {
		data, err := EncodeCheckpointWindowBinding(g, *v)
		if err != nil {
			return nil, err
		}
		return json.Marshal(data)
	})
}
func LoadCheckpointWindowBinding(g checkpointgraph.Decoder, id int) (*windowBinding, error) {
	if id == 0 {
		return nil, nil
	}
	p := new(windowBinding)
	result, err := g.LoadNode("dpa.windowBinding", id, p, func(data json.RawMessage) error {
		var state CheckpointWindowBinding
		if err := checkpointjson.DecodeBounded(data, &state, checkpointjson.ExpandedLimit); err != nil {
			return err
		}
		value, err := DecodeCheckpointWindowBinding(g, state)
		if err != nil {
			return err
		}
		*p = value
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result.(*windowBinding), nil
}

type CheckpointWindowSelection struct {
	Id         uint16 `json:"id"`
	Generation uint64 `json:"generation"`
	Key        uint32 `json:"key"`
	Selected   bool   `json:"selected"`
	Keyed      bool   `json:"keyed"`
}

func EncodeCheckpointWindowSelection(g checkpointgraph.Encoder, v windowSelection) (CheckpointWindowSelection, error) {
	var r CheckpointWindowSelection
	var err error
	r.Id, err = func() (uint16, error) { return v.id, nil }()
	if err != nil {
		return r, err
	}
	r.Generation, err = func() (uint64, error) { return v.generation, nil }()
	if err != nil {
		return r, err
	}
	r.Key, err = func() (uint32, error) { return v.key, nil }()
	if err != nil {
		return r, err
	}
	r.Selected, err = func() (bool, error) { return v.selected, nil }()
	if err != nil {
		return r, err
	}
	r.Keyed, err = func() (bool, error) { return v.keyed, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func DecodeCheckpointWindowSelection(g checkpointgraph.Decoder, v CheckpointWindowSelection) (windowSelection, error) {
	var r windowSelection
	var err error
	r.id, err = func() (uint16, error) { return v.Id, nil }()
	if err != nil {
		return r, err
	}
	r.generation, err = func() (uint64, error) { return v.Generation, nil }()
	if err != nil {
		return r, err
	}
	r.key, err = func() (uint32, error) { return v.Key, nil }()
	if err != nil {
		return r, err
	}
	r.selected, err = func() (bool, error) { return v.Selected, nil }()
	if err != nil {
		return r, err
	}
	r.keyed, err = func() (bool, error) { return v.Keyed, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func SaveCheckpointWindowSelection(g checkpointgraph.Encoder, v *windowSelection) (int, error) {
	if v == nil {
		return 0, nil
	}
	return g.SaveNode("dpa.windowSelection", v, func() (json.RawMessage, error) {
		data, err := EncodeCheckpointWindowSelection(g, *v)
		if err != nil {
			return nil, err
		}
		return json.Marshal(data)
	})
}
func LoadCheckpointWindowSelection(g checkpointgraph.Decoder, id int) (*windowSelection, error) {
	if id == 0 {
		return nil, nil
	}
	p := new(windowSelection)
	result, err := g.LoadNode("dpa.windowSelection", id, p, func(data json.RawMessage) error {
		var state CheckpointWindowSelection
		if err := checkpointjson.DecodeBounded(data, &state, checkpointjson.ExpandedLimit); err != nil {
			return err
		}
		value, err := DecodeCheckpointWindowSelection(g, state)
		if err != nil {
			return err
		}
		*p = value
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result.(*windowSelection), nil
}
