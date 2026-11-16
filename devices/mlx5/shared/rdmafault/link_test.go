// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package rdmafault

import (
	"bytes"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/roce"
	"testing"
)

type sink struct {
	blocked bool
	packets [][]byte
}

func (s *sink) TryTransmit(b []byte) bool {
	if s.blocked {
		return false
	}
	s.packets = append(s.packets, bytes.Clone(b))
	return true
}
func (s *sink) TryReceive() ([]byte, bool) { return nil, false }
func TestFaultsAndBoundedBackpressure(t *testing.T) {
	s := &sink{blocked: true}
	f := &Injector{Link: s}
	for i := 0; i < 100; i++ {
		b, _ := roce.Encode(roce.Packet{Opcode: roce.WriteOnly, QPN: 1, PSN: uint32(i), Length: 1, Payload: []byte{byte(i)}})
		if !f.TryTransmit(b) {
			break
		}
	}
	if len(f.queued) > 31 || f.Stats.Data >= 100 {
		t.Fatal("unbounded fault queue")
	}
	s.blocked = false
	f.TryReceive()
	if len(f.queued) != 0 {
		t.Fatal("queue did not drain")
	}
	for _, b := range s.packets {
		p, err := roce.Decode(b)
		if err != nil || p.Payload[0] != byte(p.PSN) {
			t.Fatal("injector corrupted payload")
		}
	}
	if f.Stats.DataDropped == 0 || f.Stats.Reordered == 0 || f.Stats.Duplicated == 0 {
		t.Fatal("expected deterministic faults", f.Stats)
	}
	f.Reset()
	if len(f.queued) != 0 || f.held != nil {
		t.Fatal("reset retained packets")
	}
}
