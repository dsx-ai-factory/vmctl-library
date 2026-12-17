// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package mlx5

import (
	"testing"

	"github.com/NVIDIA/vmctl/pkg/device"
)

func TestAttachmentUplinkPair(t *testing.T) {
	peers := []device.PeerInfo{{Port: "host", Connected: true}, {Port: "dpu-b"}}
	if hasPairedUplink("dpu", nil) || hasPairedUplink("dpu", peers[:1]) {
		t.Fatal("standalone DPU detected a second uplink")
	}
	if !hasPairedUplink("dpu", peers) {
		t.Fatal("configured second uplink must count before it connects")
	}

	for _, tc := range []struct {
		port, peer string
		want       bool
	}{
		{"dpu", "host", false},
		{"dpu", "dpu-b", true},
		{"dpu-b", "dpu", true},
		{"dpu-b", "dpu-b", false},
		{"host", "dpu-b", false},
	} {
		for _, connected := range []bool{false, true} {
			peers := []device.PeerInfo{{Port: tc.peer, Connected: connected}}
			if got := hasPairedUplink(tc.port, peers); got != tc.want {
				t.Errorf("port %s peer %+v: got %t, want %t", tc.port, peers[0], got, tc.want)
			}
		}
	}
}
