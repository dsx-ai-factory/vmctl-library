// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package functionpeer

import "testing"

func TestDevicePortNamespacesRemainIndependent(t *testing.T) {
	for _, tc := range []struct {
		cx            bool
		host, manager [2]string
	}{
		{false, [2]string{"host", "host-b"}, [2]string{"dpu", "dpu-b"}},
		{true, [2]string{"host", "host1"}, [2]string{"ecpf", "ecpf1"}},
	} {
		e, err := newPlane(nil, false, 0, tc.cx)
		if err != nil {
			t.Fatal(err)
		}
		for p := uint8(0); p < 2; p++ {
			if e.peerPort(true, p) != tc.host[p] || e.peerPort(false, p) != tc.manager[p] {
				t.Fatal("device peer namespace changed")
			}
		}
		if err := e.SetVFCapacity(1); (err != nil) != tc.cx {
			t.Fatal("VF transport policy changed")
		}
	}
}
