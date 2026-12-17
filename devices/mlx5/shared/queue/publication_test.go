// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package queue

import (
	"errors"
	"testing"

	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dma"
)

type memory struct {
	writes    [][]byte
	addresses []uint64
	fail      int
}

func (m *memory) Read(uint64, []byte) error { return nil }

var fault = errors.New("DMA failure")

func (m *memory) Write(a uint64, b []byte) error {
	m.addresses = append(m.addresses, a)
	if len(m.addresses) == m.fail {
		return fault
	}
	m.writes = append(m.writes, append([]byte(nil), b...))
	return nil
}
func TestOwnershipPublishedLastAndErrorsPropagate(t *testing.T) {
	r := dma.Ring{Pages: []uint64{0x1000}, PageShift: 12, LogSize: 2, LogStride: 7}
	for _, fail := range []int{0, 1, 2} {
		m := &memory{fail: fail}
		event := make([]byte, 64)
		event[63] = 0x20
		err := Publish(m, r, 5, event)
		if fail != 0 {
			if !errors.Is(err, fault) || len(m.writes) != fail-1 {
				t.Fatalf("failure %d: %v %+v", fail, err, m.writes)
			}
		} else if err != nil {
			t.Fatal(err)
		}
		if m.addresses[0] != 0x10c0 {
			t.Fatal("128-byte CQ offset")
		}
		if fail != 1 && (m.addresses[1] != 0x10ff || len(m.writes[0]) != 63) {
			t.Fatal("owner was not written separately")
		}
		if fail == 0 && (len(m.writes[1]) != 1 || m.writes[1][0] != 0x21) {
			t.Fatal("owner phase across wrap")
		}
	}
	if Pending(65537, 65535) != 2 || Pending(65537, 1) != 0 {
		t.Fatal("consumer rollover")
	}
}
