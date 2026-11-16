// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import (
	"bytes"
	"encoding/binary"
	"errors"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dma"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/queue"
	"testing"
)

func TestControlChannelReceiveCompletionBackpressure(t *testing.T) {
	for _, portUpdate := range []bool{false, true} {
		name := "PPCC"
		if portUpdate {
			name = "port update"
		}
		t.Run(name, func(t *testing.T) {
			memory := space(t, 8192, 1)
			defer memory.Close()
			data := make([]byte, 8192)
			binary.BigEndian.PutUint32(data[4096:], 512)
			binary.BigEndian.PutUint32(data[4100:], 7)
			binary.BigEndian.PutUint64(data[4104:], 128)
			if err := memory.Map(0, 8192, Readable|Writable, data); err != nil {
				t.Fatal(err)
			}
			var c ControlChannel
			register := make([]byte, PPCCRegisterSize)
			binary.BigEndian.PutUint32(register, 1<<16|6)
			begin := func() ([]byte, error) {
				if portUpdate {
					return c.BeginPortUpdate(0, 300, true)
				}
				return c.Begin(register)
			}
			packet, err := begin()
			if err != nil {
				t.Fatal(err)
			}
			blocked := true
			writes, completions := 0, 0
			backpressure := errors.New("CQ full")
			q := queue.ReceiveQueue{PD: 1, Ring: dma.Ring{Pages: []uint64{4096}, PageShift: 12, LogSize: 1, LogStride: 4}}
			q.CheckKey = func(key, pd uint32, address, length uint64) error {
				if key != 7 || pd != 1 || address != 128 || length != uint64(len(packet)) {
					return ErrPermission
				}
				return nil
			}
			q.WriteKey = func(key, pd uint32, address uint64, b []byte) error { writes++; return memory.Write(address, b) }
			q.Complete = func(counter uint16, length uint32) error {
				if blocked {
					return backpressure
				}
				completions++
				return nil
			}
			if err := q.Deliver(memory, 1, c.Outbound()); err != backpressure || writes != 1 || q.Consumer() != 0 {
				t.Fatal(err, writes, q.Consumer())
			}
			if retry, err := begin(); err != nil || retry != nil {
				t.Fatal(retry, err)
			}
			retry := c.Outbound()
			if !bytes.Equal(retry, packet) {
				t.Fatal("retry changed token or payload")
			}
			clear(retry)
			blocked = false
			if err := q.Deliver(memory, 1, c.Outbound()); err != nil || writes != 1 || completions != 1 || q.Consumer() != 1 {
				t.Fatal(err, writes, completions, q.Consumer())
			}
			c.MarkSent()
			if c.Outbound() != nil {
				t.Fatal("accepted request still queued")
			}
			if retry, err := begin(); err != nil || retry != nil {
				t.Fatal("resent after acceptance", retry, err)
			}
		})
	}
}
