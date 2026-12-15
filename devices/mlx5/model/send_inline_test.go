// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package model

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestSendInlineDataSegment(t *testing.T) {
	const split = 2048
	for tail := 1; tail <= 12; tail++ {
		m, mem, sq, _ := sendReuseFixture(t, split+tail, 0)
		link := &testLink{}
		m.SetPacketLink(link)
		want := allocationTCPFrame(split + tail)
		data := mem.data[0x60000 : 0x60000+split]
		clear(data[50:52]) // Request TCP checksum offload over the assembled frame.
		// An 18-byte inline Ethernet header, one DMA segment, then a short
		// inline data segment. The last descriptor starts in the second WQEBB.
		w := mem.data[0x50000:0x50050]
		w[7], w[20], w[29] = 5, 0x80, 18
		copy(w[30:48], data[:18])
		binary.BigEndian.PutUint32(w[48:], split-18)
		binary.BigEndian.PutUint32(w[52:], 0x144)
		binary.BigEndian.PutUint64(w[56:], 0x60000+18)
		binary.BigEndian.PutUint32(w[64:], 1<<31|uint32(tail))
		copy(w[68:], want[split:])
		binary.BigEndian.PutUint32(mem.data[0x30014:], 2)
		done, err := m.transmit(1, sq)
		if err != nil || !done || !sq.sendRunnable() || sq.consumer != 2 || len(link.tx) != 1 {
			t.Fatalf("tail %d: done=%t runnable=%t consumer=%d frames=%d err=%v", tail, done, sq.sendRunnable(), sq.consumer, len(link.tx), err)
		}
		if !bytes.Equal(link.tx[0], want) || patternReviewTransport(link.tx[0]) != 0 {
			t.Fatalf("tail %d: incorrect payload or TCP checksum", tail)
		}
	}
}

func TestSendInvalidInlineDataSegment(t *testing.T) {
	m, mem, sq, _ := sendReuseFixture(t, 1500, 0)
	w := mem.data[0x50000:0x50040]
	w[7] = 4
	for _, n := range []uint32{0, 13, 0x7fffffff} {
		binary.BigEndian.PutUint32(w[48:], 1<<31|n)
		if _, ok, err := m.sendFrames(sq, w); err != nil || ok {
			t.Fatalf("inline length %d: ok=%t err=%v", n, ok, err)
		}
	}
}
