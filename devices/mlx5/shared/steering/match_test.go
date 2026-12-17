// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package steering

import "testing"

func TestMaskedMatchAgainstByteReference(t *testing.T) {
	for seed := 0; seed < 256; seed++ {
		var mask, value, packet [512]byte
		for i := range mask {
			if (i+seed)%17 == 0 {
				mask[i] = byte(seed + i)
				value[i] = byte(i)
				packet[i] = value[i]
			}
		}
		words := SignificantWords(mask[:])
		if !Matches(&packet, words, mask[:], value[:]) {
			t.Fatal("equal masked values rejected")
		}
		packet[seed] ^= 255
		want := true
		for i := range mask {
			if packet[i]&mask[i] != value[i]&mask[i] {
				want = false
			}
		}
		if Matches(&packet, words, mask[:], value[:]) != want {
			t.Fatalf("seed %d", seed)
		}
	}
}
