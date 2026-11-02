// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

//go:build cgo

package model

import "testing"

func TestTransmitNativeDMABuffers(t *testing.T) {
	for _, mss := range []int{0, 8948} {
		size := 9000
		if mss != 0 {
			size = 64054
		}
		m, mem, sq, link := sendReuseFixture(t, size, mss)
		m.memory = borrowedMemory{mem}
		count := 1
		if mss != 0 {
			count = (64000 + mss - 1) / mss
		}
		for range 2 {
			sendReuseCycle(t, m, mem, sq, link, count)
		}
	}
}
