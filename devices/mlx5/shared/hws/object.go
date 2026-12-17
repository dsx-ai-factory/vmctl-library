// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package hws

import "encoding/binary"

const (
	Definer uint16 = 0x18
	STE     uint16 = 0x42
	STC     uint16 = 0x40
	ARG     uint16 = 0x23
	Pattern uint16 = 0x43
	RTC     uint16 = 0x41
)

// ArgumentCountLog sets the default advertised capacity and ARG storage budget.
// DOCA reserves 512 64-byte slots in addition to its 64 MiB core action pool.
const ArgumentCountLog = 21
const ArgumentSlots = 1 << ArgumentCountLog

func IsObjectType(kind uint16) bool {
	return kind == Pattern || kind == ARG || kind == Definer || kind == STE || kind == STC || kind == RTC
}

func ValidLeaf(kind uint16, ctx []byte) bool {
	if len(ctx) != 128 {
		return false
	}
	switch kind {
	case STE, STC:
		return allZero(ctx[:17]) && (ctx[17] == 0 || ctx[17] == 1 || ctx[17] == 0xa || ctx[17] == 0xb || ctx[17] == 0xc) && allZero(ctx[18:])
	case Definer:
		// SELECT format has nine DW selectors, eight byte selectors and a 44-byte
		// mask. The preceding 20-byte control region is not supported. Selectors
		// are opaque eight-bit parser offsets; execution/field interpretation is a
		// later interface, not an excuse to advertise matching support here.
		return allZero(ctx[:18]) && binary.BigEndian.Uint16(ctx[18:20]) == 61 &&
			allZero(ctx[20:32]) && allZero(ctx[40:43]) && allZero(ctx[44:48]) && allZero(ctx[56:84])
	}
	return false
}
