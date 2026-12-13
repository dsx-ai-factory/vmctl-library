// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package model

import (
	"encoding/hex"
	"testing"
)

func TestIndependentFDBHashDefiners(t *testing.T) {
	for _, tc := range []struct {
		name, descriptor string
		paired           bool
		status           byte
	}{
		{"paired hash transition", "000000000000000000000000000000000000003d000000000000000000000000000000950000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000fffff0000000000000000000", true, 0},
		{"paired bucket and ethernet", "000000000000000000000000000000000000003d00000000000000000000000008020100000095930000000000000000000000002425000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000f000ffffffffffffff10130000ffffffffffffffffffff000000000000", true, 3},
		{"standalone bucket and ethernet", "000000000000000000000000000000000000003d00000000000000000000000008020100000095930000000000000000000000002425000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000f000ffffffffffffff10130000ffffffffffffffffffff000000000000", false, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, _ := sfManager(t)
			in := hwsRequest(steeringUID(t, m), hwsDefiner, 0, 144)
			if tc.paired {
				m.SetPairedUplinks(true)
			}
			ctx, err := hex.DecodeString(tc.descriptor)
			if err != nil || len(ctx) != 128 {
				t.Fatal("invalid definer fixture")
			}
			copy(in[16:], ctx)
			ownerStatus(t, m, 0xa00, in, 16, tc.status)
		})
	}
}
