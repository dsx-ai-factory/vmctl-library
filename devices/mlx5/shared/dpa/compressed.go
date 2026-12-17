// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

func encodeI(op, rd, f, rs, imm uint32) uint32 {
	return ((imm & 4095) << 20) | (rs << 15) | (f << 12) | (rd << 7) | op
}
func encodeR(op, rd, f, a, b, top uint32) uint32 {
	return (top << 25) | (b << 20) | (a << 15) | (f << 12) | (rd << 7) | op
}
func encodeS(f, a, b, imm uint32) uint32 {
	return ((imm & 0xfe0) << 20) | (b << 20) | (a << 15) | (f << 12) | ((imm & 31) << 7) | 0x23
}

// expandCompressed implements the integer RV64C forms. Floating-point forms and
// reserved encodings fail explicitly. Hints have their architectural no-op effect.
func expandCompressed(raw uint16) (uint32, bool) {
	x := uint32(raw)
	q := x & 3
	f := x >> 13
	rd := (x >> 7) & 31
	rs2 := (x >> 2) & 31
	a := 8 + ((x >> 7) & 7)
	b := 8 + ((x >> 2) & 7)
	imm := uint32(signed(((x>>12)&1)<<5|((x>>2)&31), 6))
	switch q {
	case 0:
		switch f {
		case 0:
			n := ((x>>7)&15)<<6 | ((x>>11)&3)<<4 | ((x>>5)&1)<<3 | ((x>>6)&1)<<2
			if n == 0 {
				return 0, false
			}
			return encodeI(0x13, b, 0, 2, n), true
		case 2, 6:
			n := ((x>>5)&1)<<6 | ((x>>10)&7)<<3 | ((x>>6)&1)<<2
			if f == 2 {
				return encodeI(3, b, 2, a, n), true
			}
			return encodeS(2, a, b, n), true
		case 3, 7:
			n := ((x>>5)&3)<<6 | ((x>>10)&7)<<3
			if f == 3 {
				return encodeI(3, b, 3, a, n), true
			}
			return encodeS(3, a, b, n), true
		}
	case 1:
		switch f {
		case 0:
			return encodeI(0x13, rd, 0, rd, imm), true
		case 1:
			if rd == 0 {
				return 0, false
			}
			return encodeI(0x1b, rd, 0, rd, imm), true
		case 2:
			return encodeI(0x13, rd, 0, 0, imm), true
		case 3:
			if rd == 2 {
				n := uint32(signed(((x>>12)&1)<<9|((x>>3)&3)<<7|((x>>5)&1)<<6|((x>>2)&1)<<5|((x>>6)&1)<<4, 10))
				if n == 0 {
					return 0, false
				}
				return encodeI(0x13, 2, 0, 2, n), true
			}
			if imm == 0 {
				return 0, false
			}
			return (imm << 12) | (rd << 7) | 0x37, true
		case 4:
			switch (x >> 10) & 3 {
			case 0:
				return encodeI(0x13, a, 5, a, imm&63), true
			case 1:
				return encodeI(0x13, a, 5, a, (imm&63)|0x400), true
			case 2:
				return encodeI(0x13, a, 7, a, imm), true
			case 3:
				sub := (x >> 5) & 3
				if (x>>12)&1 != 0 {
					switch sub {
					case 0:
						return encodeR(0x3b, a, 0, a, b, 32), true
					case 1:
						return encodeR(0x3b, a, 0, a, b, 0), true
					default:
						return 0, false
					}
				}
				switch sub {
				case 0:
					return encodeR(0x33, a, 0, a, b, 32), true
				case 1:
					return encodeR(0x33, a, 4, a, b, 0), true
				case 2:
					return encodeR(0x33, a, 6, a, b, 0), true
				case 3:
					return encodeR(0x33, a, 7, a, b, 0), true
				}
			}
		case 5:
			n := uint32(signed(((x>>12)&1)<<11|((x>>8)&1)<<10|((x>>9)&3)<<8|((x>>6)&1)<<7|((x>>7)&1)<<6|((x>>2)&1)<<5|((x>>11)&1)<<4|((x>>3)&7)<<1, 12))
			return ((n & 0x100000) << 11) | ((n & 0x7fe) << 20) | ((n & 0x800) << 9) | (n & 0xff000) | 0x6f, true
		case 6, 7:
			n := uint32(signed(((x>>12)&1)<<8|((x>>5)&3)<<6|((x>>2)&1)<<5|((x>>10)&3)<<3|((x>>3)&3)<<1, 9))
			return ((n & 0x1000) << 19) | ((n & 0x7e0) << 20) | (a << 15) | ((f - 6) << 12) | ((n & 30) << 7) | ((n & 0x800) >> 4) | 0x63, true
		}
	case 2:
		switch f {
		case 0:
			return encodeI(0x13, rd, 1, rd, imm&63), true
		case 2:
			if rd == 0 {
				return 0, false
			}
			n := ((x>>2)&3)<<6 | ((x>>12)&1)<<5 | ((x>>4)&7)<<2
			return encodeI(3, rd, 2, 2, n), true
		case 3:
			if rd == 0 {
				return 0, false
			}
			n := ((x>>2)&7)<<6 | ((x>>12)&1)<<5 | ((x>>5)&3)<<3
			return encodeI(3, rd, 3, 2, n), true
		case 4:
			if (x>>12)&1 == 0 {
				if rs2 == 0 {
					if rd == 0 {
						return 0, false
					}
					return encodeI(0x67, 0, 0, rd, 0), true
				}
				return encodeR(0x33, rd, 0, 0, rs2, 0), true
			}
			if rs2 == 0 {
				if rd == 0 {
					return 0x100073, true
				}
				return encodeI(0x67, 1, 0, rd, 0), true
			}
			return encodeR(0x33, rd, 0, rd, rs2, 0), true
		case 6:
			n := ((x>>7)&3)<<6 | ((x>>9)&15)<<2
			return encodeS(2, 2, rs2, n), true
		case 7:
			n := ((x>>7)&7)<<6 | ((x>>10)&7)<<3
			return encodeS(3, 2, rs2, n), true
		}
	}
	return 0, false
}
