// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package queue

import (
	"bytes"
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dma"
	"testing"
)

func TestReceiveScatterAndCompletionRetry(t *testing.T) {
	memory := make(sendMemory, 8192)
	for i := 0; i < 2; i++ {
		binary.BigEndian.PutUint32(memory[4096+i*16:], 3)
		binary.BigEndian.PutUint32(memory[4100+i*16:], uint32(i+1))
		binary.BigEndian.PutUint64(memory[4104+i*16:], uint64(i*16))
	}
	writes, completions := 0, 0
	revoked := true
	blocked := true
	q := ReceiveQueue{PD: 7, Ring: dma.Ring{Pages: []uint64{4096}, PageShift: 12, LogSize: 1, LogStride: 5}}
	q.CheckKey = func(key, pd uint32, address, length uint64) error {
		if pd != 7 || key == 2 && revoked {
			return fault
		}
		return nil
	}
	q.WriteKey = func(key, pd uint32, address uint64, b []byte) error { writes++; return memory.Write(address, b) }
	q.Complete = func(counter uint16, length uint32) error {
		if blocked {
			return fault
		}
		if counter != 0 || length != 6 {
			t.Fatal(counter, length)
		}
		completions++
		return nil
	}
	payload := []byte("abcdef")
	if err := q.Deliver(memory, 1, payload); err != fault || writes != 0 {
		t.Fatal("preflight failed", err, writes)
	}
	revoked = false
	if err := q.Deliver(memory, 1, payload); err != fault || writes != 2 || q.Consumer() != 0 {
		t.Fatal(err, writes)
	}
	if !bytes.Equal(memory[:3], payload[:3]) || !bytes.Equal(memory[16:19], payload[3:]) {
		t.Fatal(memory[:20])
	}
	if err := q.Deliver(memory, 1, []byte("other")); err != ErrReceive {
		t.Fatal(err)
	}
	blocked = false
	if err := q.Deliver(memory, 1, payload); err != nil || writes != 2 || completions != 1 || q.Consumer() != 1 {
		t.Fatal(err, writes, completions)
	}
	if err := q.Deliver(memory, 1, payload); err != ErrReceive {
		t.Fatal("no posted receive", err)
	}
}

func TestReceive2048EntryRingWrap(t *testing.T) {
	memory := make(sendMemory, 65536)
	pages := make([]uint64, 8)
	for i := range pages {
		pages[i] = uint64(4096 + i*4096)
	}
	for i := 0; i < 2048; i++ {
		w := memory[4096+i*16:]
		binary.BigEndian.PutUint32(w, 1)
		binary.BigEndian.PutUint32(w[4:], 7)
		binary.BigEndian.PutUint64(w[8:], 128)
	}
	count := 0
	q := ReceiveQueue{PD: 9, Ring: dma.Ring{Pages: pages, PageShift: 12, LogSize: 11, LogStride: 4},
		CheckKey: func(key, pd uint32, address, length uint64) error {
			if key != 7 || pd != 9 || address != 128 || length != 1 {
				return fault
			}
			return nil
		},
		WriteKey: func(key, pd uint32, address uint64, b []byte) error { return memory.Write(address, b) },
		Complete: func(counter uint16, length uint32) error {
			if int(counter) != count || length != 1 {
				t.Fatal(counter, length, count)
			}
			count++
			return nil
		},
	}
	for i := 0; i < 2048; i++ {
		if err := q.Deliver(memory, 2048, []byte{byte(i)}); err != nil {
			t.Fatal(i, err)
		}
	}
	if err := q.Deliver(memory, 2048, []byte{1}); err != ErrReceive || count != 2048 {
		t.Fatal("empty ring", err, count)
	}
	if err := q.Deliver(memory, 2049, []byte{0x42}); err != nil || count != 2049 || memory[128] != 0x42 {
		t.Fatal("wrapped entry", err, count)
	}
}
