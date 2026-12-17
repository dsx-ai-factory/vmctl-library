// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package qos

// Congestion implements RoCE RP/NP per-priority enable policy and NP CNP DSCP.
// The command envelopes and NP layout follow upstream mlx5_ifc.h; selector 8
// is the exact vendor driver cnp_dscp sysfs request. Other protocol/field
// selectors remain unsupported, including congestion algorithms and counters.
func (p *Port) Congestion(op uint16, in, out []byte) byte {
	switch op {
	case 0x822, 0x823:
		if len(in) != 16 || len(out) != 16 {
			return 3
		}
		fields := []field{{0, 16}, {88, 4}, {92, 4}}
		if op == 0x823 {
			fields = append(fields, field{96, 1})
		}
		priority, protocol := get(in, 88, 4), get(in, 92, 4)
		if !valid(in, fields...) || get(in, 0, 16) != uint64(op) || priority > 7 || protocol != 1 && protocol != 2 {
			return 3
		}
		policy := &p.RPEnabled
		if protocol == 2 {
			policy = &p.NPEnabled
		}
		mask := byte(1 << priority)
		if op == 0x823 {
			*policy &^= mask
			if get(in, 96, 1) != 0 {
				*policy |= mask
			}
		}
		clear(out)
		if op == 0x822 && *policy&mask != 0 {
			put(out, 96, 1, 1)
		}
		return 0
	case 0x824:
		if len(in) != 16 || len(out) != 272 {
			return 3
		}
		if !valid(in, field{0, 16}, field{92, 4}) || get(in, 0, 16) != uint64(op) || get(in, 92, 4) != 2 {
			return 3
		}
		clear(out)
		put(out, 128+210, 6, uint64(p.CNPDSCP))
		return 0
	case 0x825:
		if len(in) != 288 || len(out) != 16 {
			return 3
		}
		if !valid(in, field{0, 16}, field{92, 4}, field{96, 32}, field{256 + 210, 6}) || get(in, 0, 16) != uint64(op) || get(in, 92, 4) != 2 || get(in, 96, 32) != 8 {
			return 3
		}
		p.CNPDSCP = byte(get(in, 256+210, 6))
		clear(out)
		return 0
	default:
		return 2
	}
}
