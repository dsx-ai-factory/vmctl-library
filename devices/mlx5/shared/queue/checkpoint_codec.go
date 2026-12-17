// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
// Code generated from reviewed checkpoint field selections; DO NOT EDIT.
package queue

import (
	"encoding/json"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/checkpointgraph"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/checkpointjson"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dma"
)

type CheckpointCopyQueue struct {
	QPN           uint32   `json:"QPN"`
	PD            uint32   `json:"PD"`
	Ring          dma.Ring `json:"Ring"`
	Consumer      uint32   `json:"consumer"`
	Copied        bool     `json:"copied"`
	PendingBlocks uint32   `json:"pendingBlocks"`
	PendingOpcode byte     `json:"pendingOpcode"`
	Unsignaled    bool     `json:"unsignaled"`
}

func EncodeCheckpointCopyQueue(g checkpointgraph.Encoder, v CopyQueue) (CheckpointCopyQueue, error) {
	var r CheckpointCopyQueue
	var err error
	r.QPN, err = func() (uint32, error) { return v.QPN, nil }()
	if err != nil {
		return r, err
	}
	r.PD, err = func() (uint32, error) { return v.PD, nil }()
	if err != nil {
		return r, err
	}
	r.Ring, err = func() (dma.Ring, error) { return v.Ring, nil }()
	if err != nil {
		return r, err
	}
	r.Consumer, err = func() (uint32, error) { return v.consumer, nil }()
	if err != nil {
		return r, err
	}
	r.Copied, err = func() (bool, error) { return v.copied, nil }()
	if err != nil {
		return r, err
	}
	r.PendingBlocks, err = func() (uint32, error) { return v.pendingBlocks, nil }()
	if err != nil {
		return r, err
	}
	r.PendingOpcode, err = func() (byte, error) { return v.pendingOpcode, nil }()
	if err != nil {
		return r, err
	}
	r.Unsignaled, err = func() (bool, error) { return v.unsignaled, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func DecodeCheckpointCopyQueue(g checkpointgraph.Decoder, v CheckpointCopyQueue) (CopyQueue, error) {
	var r CopyQueue
	var err error
	r.QPN, err = func() (uint32, error) { return v.QPN, nil }()
	if err != nil {
		return r, err
	}
	r.PD, err = func() (uint32, error) { return v.PD, nil }()
	if err != nil {
		return r, err
	}
	r.Ring, err = func() (dma.Ring, error) { return v.Ring, nil }()
	if err != nil {
		return r, err
	}
	r.consumer, err = func() (uint32, error) { return v.Consumer, nil }()
	if err != nil {
		return r, err
	}
	r.copied, err = func() (bool, error) { return v.Copied, nil }()
	if err != nil {
		return r, err
	}
	r.pendingBlocks, err = func() (uint32, error) { return v.PendingBlocks, nil }()
	if err != nil {
		return r, err
	}
	r.pendingOpcode, err = func() (byte, error) { return v.PendingOpcode, nil }()
	if err != nil {
		return r, err
	}
	r.unsignaled, err = func() (bool, error) { return v.Unsignaled, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func SaveCheckpointCopyQueue(g checkpointgraph.Encoder, v *CopyQueue) (int, error) {
	if v == nil {
		return 0, nil
	}
	return g.SaveNode("queue.CopyQueue", v, func() (json.RawMessage, error) {
		data, err := EncodeCheckpointCopyQueue(g, *v)
		if err != nil {
			return nil, err
		}
		return json.Marshal(data)
	})
}
func LoadCheckpointCopyQueue(g checkpointgraph.Decoder, id int) (*CopyQueue, error) {
	if id == 0 {
		return nil, nil
	}
	p := new(CopyQueue)
	result, err := g.LoadNode("queue.CopyQueue", id, p, func(data json.RawMessage) error {
		var state CheckpointCopyQueue
		if err := checkpointjson.DecodeBounded(data, &state, checkpointjson.ExpandedLimit); err != nil {
			return err
		}
		value, err := DecodeCheckpointCopyQueue(g, state)
		if err != nil {
			return err
		}
		*p = value
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result.(*CopyQueue), nil
}

type CheckpointReceiveQueue struct {
	PD       uint32   `json:"PD"`
	Ring     dma.Ring `json:"Ring"`
	Consumer uint32   `json:"consumer"`
	Pending  int      `json:"pending"`
}

func EncodeCheckpointReceiveQueue(g checkpointgraph.Encoder, v ReceiveQueue) (CheckpointReceiveQueue, error) {
	var r CheckpointReceiveQueue
	var err error
	r.PD, err = func() (uint32, error) { return v.PD, nil }()
	if err != nil {
		return r, err
	}
	r.Ring, err = func() (dma.Ring, error) { return v.Ring, nil }()
	if err != nil {
		return r, err
	}
	r.Consumer, err = func() (uint32, error) { return v.consumer, nil }()
	if err != nil {
		return r, err
	}
	r.Pending, err = SaveCheckpointPendingReceive(g, v.pending)
	if err != nil {
		return r, err
	}
	return r, nil
}
func DecodeCheckpointReceiveQueue(g checkpointgraph.Decoder, v CheckpointReceiveQueue) (ReceiveQueue, error) {
	var r ReceiveQueue
	var err error
	r.PD, err = func() (uint32, error) { return v.PD, nil }()
	if err != nil {
		return r, err
	}
	r.Ring, err = func() (dma.Ring, error) { return v.Ring, nil }()
	if err != nil {
		return r, err
	}
	r.consumer, err = func() (uint32, error) { return v.Consumer, nil }()
	if err != nil {
		return r, err
	}
	r.pending, err = LoadCheckpointPendingReceive(g, v.Pending)
	if err != nil {
		return r, err
	}
	return r, nil
}
func SaveCheckpointReceiveQueue(g checkpointgraph.Encoder, v *ReceiveQueue) (int, error) {
	if v == nil {
		return 0, nil
	}
	return g.SaveNode("queue.ReceiveQueue", v, func() (json.RawMessage, error) {
		data, err := EncodeCheckpointReceiveQueue(g, *v)
		if err != nil {
			return nil, err
		}
		return json.Marshal(data)
	})
}
func LoadCheckpointReceiveQueue(g checkpointgraph.Decoder, id int) (*ReceiveQueue, error) {
	if id == 0 {
		return nil, nil
	}
	p := new(ReceiveQueue)
	result, err := g.LoadNode("queue.ReceiveQueue", id, p, func(data json.RawMessage) error {
		var state CheckpointReceiveQueue
		if err := checkpointjson.DecodeBounded(data, &state, checkpointjson.ExpandedLimit); err != nil {
			return err
		}
		value, err := DecodeCheckpointReceiveQueue(g, state)
		if err != nil {
			return err
		}
		*p = value
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result.(*ReceiveQueue), nil
}

type CheckpointSendQueue struct {
	QPN      uint32   `json:"QPN"`
	PD       uint32   `json:"PD"`
	Ring     dma.Ring `json:"Ring"`
	Consumer uint32   `json:"consumer"`
	Pending  int      `json:"pending"`
}

func EncodeCheckpointSendQueue(g checkpointgraph.Encoder, v SendQueue) (CheckpointSendQueue, error) {
	var r CheckpointSendQueue
	var err error
	r.QPN, err = func() (uint32, error) { return v.QPN, nil }()
	if err != nil {
		return r, err
	}
	r.PD, err = func() (uint32, error) { return v.PD, nil }()
	if err != nil {
		return r, err
	}
	r.Ring, err = func() (dma.Ring, error) { return v.Ring, nil }()
	if err != nil {
		return r, err
	}
	r.Consumer, err = func() (uint32, error) { return v.consumer, nil }()
	if err != nil {
		return r, err
	}
	r.Pending, err = SaveCheckpointPendingSend(g, v.pending)
	if err != nil {
		return r, err
	}
	return r, nil
}
func DecodeCheckpointSendQueue(g checkpointgraph.Decoder, v CheckpointSendQueue) (SendQueue, error) {
	var r SendQueue
	var err error
	r.QPN, err = func() (uint32, error) { return v.QPN, nil }()
	if err != nil {
		return r, err
	}
	r.PD, err = func() (uint32, error) { return v.PD, nil }()
	if err != nil {
		return r, err
	}
	r.Ring, err = func() (dma.Ring, error) { return v.Ring, nil }()
	if err != nil {
		return r, err
	}
	r.consumer, err = func() (uint32, error) { return v.Consumer, nil }()
	if err != nil {
		return r, err
	}
	r.pending, err = LoadCheckpointPendingSend(g, v.Pending)
	if err != nil {
		return r, err
	}
	return r, nil
}
func SaveCheckpointSendQueue(g checkpointgraph.Encoder, v *SendQueue) (int, error) {
	if v == nil {
		return 0, nil
	}
	return g.SaveNode("queue.SendQueue", v, func() (json.RawMessage, error) {
		data, err := EncodeCheckpointSendQueue(g, *v)
		if err != nil {
			return nil, err
		}
		return json.Marshal(data)
	})
}
func LoadCheckpointSendQueue(g checkpointgraph.Decoder, id int) (*SendQueue, error) {
	if id == 0 {
		return nil, nil
	}
	p := new(SendQueue)
	result, err := g.LoadNode("queue.SendQueue", id, p, func(data json.RawMessage) error {
		var state CheckpointSendQueue
		if err := checkpointjson.DecodeBounded(data, &state, checkpointjson.ExpandedLimit); err != nil {
			return err
		}
		value, err := DecodeCheckpointSendQueue(g, state)
		if err != nil {
			return err
		}
		*p = value
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result.(*SendQueue), nil
}

type CheckpointPendingReceive struct {
	Payload  []byte                     `json:"payload"`
	Segments []CheckpointReceiveSegment `json:"segments"`
	Next     int                        `json:"next"`
}

func EncodeCheckpointPendingReceive(g checkpointgraph.Encoder, v pendingReceive) (CheckpointPendingReceive, error) {
	var r CheckpointPendingReceive
	var err error
	r.Payload, err = func(v1 []byte) ([]byte, error) {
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
	}(v.payload)
	if err != nil {
		return r, err
	}
	r.Segments, err = func(v2 []receiveSegment) ([]CheckpointReceiveSegment, error) {
		if v2 == nil {
			return nil, nil
		}
		r2 := make([]CheckpointReceiveSegment, len(v2))
		for i := range v2 {
			item, err := EncodeCheckpointReceiveSegment(g, v2[i])
			if err != nil {
				return r2, err
			}
			r2[i] = item
		}
		return r2, nil
	}(v.segments)
	if err != nil {
		return r, err
	}
	r.Next, err = func() (int, error) { return v.next, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func DecodeCheckpointPendingReceive(g checkpointgraph.Decoder, v CheckpointPendingReceive) (pendingReceive, error) {
	var r pendingReceive
	var err error
	r.payload, err = func(v3 []byte) ([]byte, error) {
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
	}(v.Payload)
	if err != nil {
		return r, err
	}
	r.segments, err = func(v4 []CheckpointReceiveSegment) ([]receiveSegment, error) {
		if v4 == nil {
			return nil, nil
		}
		r4 := make([]receiveSegment, len(v4))
		for i := range v4 {
			item, err := DecodeCheckpointReceiveSegment(g, v4[i])
			if err != nil {
				return r4, err
			}
			r4[i] = item
		}
		return r4, nil
	}(v.Segments)
	if err != nil {
		return r, err
	}
	r.next, err = func() (int, error) { return v.Next, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func SaveCheckpointPendingReceive(g checkpointgraph.Encoder, v *pendingReceive) (int, error) {
	if v == nil {
		return 0, nil
	}
	return g.SaveNode("queue.pendingReceive", v, func() (json.RawMessage, error) {
		data, err := EncodeCheckpointPendingReceive(g, *v)
		if err != nil {
			return nil, err
		}
		return json.Marshal(data)
	})
}
func LoadCheckpointPendingReceive(g checkpointgraph.Decoder, id int) (*pendingReceive, error) {
	if id == 0 {
		return nil, nil
	}
	p := new(pendingReceive)
	result, err := g.LoadNode("queue.pendingReceive", id, p, func(data json.RawMessage) error {
		var state CheckpointPendingReceive
		if err := checkpointjson.DecodeBounded(data, &state, checkpointjson.ExpandedLimit); err != nil {
			return err
		}
		value, err := DecodeCheckpointPendingReceive(g, state)
		if err != nil {
			return err
		}
		*p = value
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result.(*pendingReceive), nil
}

type CheckpointPendingSend struct {
	Counter   uint32 `json:"counter"`
	Blocks    uint32 `json:"blocks"`
	Signaled  bool   `json:"signaled"`
	Delivered bool   `json:"delivered"`
	Payload   []byte `json:"payload"`
}

func EncodeCheckpointPendingSend(g checkpointgraph.Encoder, v pendingSend) (CheckpointPendingSend, error) {
	var r CheckpointPendingSend
	var err error
	r.Counter, err = func() (uint32, error) { return v.counter, nil }()
	if err != nil {
		return r, err
	}
	r.Blocks, err = func() (uint32, error) { return v.blocks, nil }()
	if err != nil {
		return r, err
	}
	r.Signaled, err = func() (bool, error) { return v.signaled, nil }()
	if err != nil {
		return r, err
	}
	r.Delivered, err = func() (bool, error) { return v.delivered, nil }()
	if err != nil {
		return r, err
	}
	r.Payload, err = func(v5 []byte) ([]byte, error) {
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
	}(v.payload)
	if err != nil {
		return r, err
	}
	return r, nil
}
func DecodeCheckpointPendingSend(g checkpointgraph.Decoder, v CheckpointPendingSend) (pendingSend, error) {
	var r pendingSend
	var err error
	r.counter, err = func() (uint32, error) { return v.Counter, nil }()
	if err != nil {
		return r, err
	}
	r.blocks, err = func() (uint32, error) { return v.Blocks, nil }()
	if err != nil {
		return r, err
	}
	r.signaled, err = func() (bool, error) { return v.Signaled, nil }()
	if err != nil {
		return r, err
	}
	r.delivered, err = func() (bool, error) { return v.Delivered, nil }()
	if err != nil {
		return r, err
	}
	r.payload, err = func(v6 []byte) ([]byte, error) {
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
	}(v.Payload)
	if err != nil {
		return r, err
	}
	return r, nil
}
func SaveCheckpointPendingSend(g checkpointgraph.Encoder, v *pendingSend) (int, error) {
	if v == nil {
		return 0, nil
	}
	return g.SaveNode("queue.pendingSend", v, func() (json.RawMessage, error) {
		data, err := EncodeCheckpointPendingSend(g, *v)
		if err != nil {
			return nil, err
		}
		return json.Marshal(data)
	})
}
func LoadCheckpointPendingSend(g checkpointgraph.Decoder, id int) (*pendingSend, error) {
	if id == 0 {
		return nil, nil
	}
	p := new(pendingSend)
	result, err := g.LoadNode("queue.pendingSend", id, p, func(data json.RawMessage) error {
		var state CheckpointPendingSend
		if err := checkpointjson.DecodeBounded(data, &state, checkpointjson.ExpandedLimit); err != nil {
			return err
		}
		value, err := DecodeCheckpointPendingSend(g, state)
		if err != nil {
			return err
		}
		*p = value
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result.(*pendingSend), nil
}

type CheckpointReceiveSegment struct {
	Key     uint32 `json:"key"`
	Address uint64 `json:"address"`
	Start   int    `json:"start"`
	End     int    `json:"end"`
}

func EncodeCheckpointReceiveSegment(g checkpointgraph.Encoder, v receiveSegment) (CheckpointReceiveSegment, error) {
	var r CheckpointReceiveSegment
	var err error
	r.Key, err = func() (uint32, error) { return v.key, nil }()
	if err != nil {
		return r, err
	}
	r.Address, err = func() (uint64, error) { return v.address, nil }()
	if err != nil {
		return r, err
	}
	r.Start, err = func() (int, error) { return v.start, nil }()
	if err != nil {
		return r, err
	}
	r.End, err = func() (int, error) { return v.end, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func DecodeCheckpointReceiveSegment(g checkpointgraph.Decoder, v CheckpointReceiveSegment) (receiveSegment, error) {
	var r receiveSegment
	var err error
	r.key, err = func() (uint32, error) { return v.Key, nil }()
	if err != nil {
		return r, err
	}
	r.address, err = func() (uint64, error) { return v.Address, nil }()
	if err != nil {
		return r, err
	}
	r.start, err = func() (int, error) { return v.Start, nil }()
	if err != nil {
		return r, err
	}
	r.end, err = func() (int, error) { return v.End, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func SaveCheckpointReceiveSegment(g checkpointgraph.Encoder, v *receiveSegment) (int, error) {
	if v == nil {
		return 0, nil
	}
	return g.SaveNode("queue.receiveSegment", v, func() (json.RawMessage, error) {
		data, err := EncodeCheckpointReceiveSegment(g, *v)
		if err != nil {
			return nil, err
		}
		return json.Marshal(data)
	})
}
func LoadCheckpointReceiveSegment(g checkpointgraph.Decoder, id int) (*receiveSegment, error) {
	if id == 0 {
		return nil, nil
	}
	p := new(receiveSegment)
	result, err := g.LoadNode("queue.receiveSegment", id, p, func(data json.RawMessage) error {
		var state CheckpointReceiveSegment
		if err := checkpointjson.DecodeBounded(data, &state, checkpointjson.ExpandedLimit); err != nil {
			return err
		}
		value, err := DecodeCheckpointReceiveSegment(g, state)
		if err != nil {
			return err
		}
		*p = value
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result.(*receiveSegment), nil
}
