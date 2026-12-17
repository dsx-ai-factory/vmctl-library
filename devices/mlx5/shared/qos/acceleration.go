// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package qos

// ROCE_ACCL exposes per-plane, probe-mismatch and forced-routing configuration
// plus the software RC adaptive retry and transmit-window controls.
// Select/value bits use MSB wire offsets.
// Advanced timeout profiles and every other acceleration control are rejected.
func (p *Port) acceleration(write bool, in, out []byte) byte {
	if !valid(in, field{23, 1}, field{55, 1}, field{31, 1}, field{63, 1}, field{30, 1}, field{62, 1}, field{20, 1}, field{74, 2}, field{26, 1}, field{58, 1}) || get(in, 74, 2) > 1 {
		return 3
	}
	if write {
		if get(in, 26, 1) != 0 {
			p.AdaptiveRoutingForce = get(in, 58, 1) != 0
		}
		if get(in, 20, 1) != 0 {
			p.CCProbeMPMode = byte(get(in, 74, 2))
		}
		if get(in, 30, 1) != 0 {
			p.TxWindow = get(in, 62, 1) != 0
		}
		if get(in, 23, 1) != 0 {
			p.CCPerPlane = get(in, 55, 1) != 0
		}
		if get(in, 31, 1) != 0 {
			p.AdaptiveRetransmission = get(in, 63, 1) != 0
		}
	}
	clear(out)
	if !write {
		put(out, 26, 1, 1)
		put(out, 20, 1, 1)
		put(out, 23, 1, 1)
		put(out, 31, 1, 1)
		put(out, 30, 1, 1)
	}
	put(out, 58, 1, boolByte(p.AdaptiveRoutingForce))
	put(out, 74, 2, uint64(p.CCProbeMPMode))
	put(out, 55, 1, boolByte(p.CCPerPlane))
	put(out, 63, 1, boolByte(p.AdaptiveRetransmission))
	put(out, 62, 1, boolByte(p.TxWindow))
	return 0
}
