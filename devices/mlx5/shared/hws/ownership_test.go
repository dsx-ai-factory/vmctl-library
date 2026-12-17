// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package hws

import "testing"

func TestKernelFDBHandoffAuthority(t *testing.T) {
	for uid := uint16(0); uid < 3; uid++ {
		for owner := uint16(0); owner < 3; owner++ {
			for kind := byte(0); kind < 5; kind++ {
				for vp := uint16(0); vp < 2; vp++ {
					for flags := 0; flags < 8; flags++ {
						got := KernelFDBHandoff(uid, owner, kind, vp, flags&1 != 0, flags&2 != 0, flags&4 != 0)
						want := uid == 0 && owner > 0 && kind == 4 && vp == 0 && flags == 7
						if got != want {
							t.Fatalf("uid=%d owner=%d kind=%d vp=%d flags=%d", uid, owner, kind, vp, flags)
						}
					}
				}
			}
		}
	}
}
