// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package qos

// PIPG follows the public mstflint register layout. This software port supports
// a uniform four-byte resolution, from the standard 12-byte gap to 1020 bytes.
const PIPG uint16 = 0x5017

func (p *Port) NegotiateIPG()    { p.IPGOperational = p.IPGAdmin }
func (p *Port) IPGBytes() uint32 { return uint32(p.IPGOperational) * 4 }

func (p *Port) pipg(write bool, in, out []byte) byte {
	if !valid(in, field{8, 8}, field{18, 2}, field{22, 8}, field{35, 1}, field{36, 6}, field{42, 4}, field{46, 8}, field{54, 8}) || get(in, 8, 8) != 1 || get(in, 18, 2) != 0 {
		return 3
	}
	index := get(in, 36, 6)
	if !(index == 0 || index == 1 || index == 2 || index >= 4 && index <= 18 || index == 20 || index == 21 || index == 24 || index == 32) {
		return 3
	}
	if write {
		value := get(in, 54, 8)
		if value < 3 {
			return 3
		}
		p.IPGAdmin = byte(value)
	}
	clear(out)
	put(out, 8, 8, 1)
	put(out, 22, 8, uint64(p.IPGOperational))
	put(out, 36, 6, index)
	put(out, 42, 4, 3)
	put(out, 46, 8, 255)
	put(out, 54, 8, uint64(p.IPGAdmin))
	return 0
}
