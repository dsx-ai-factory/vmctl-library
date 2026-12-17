// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package queue

// ReservedReceiveIDs assigns disjoint numbers to the two bounded kernel-only
// receive pools. Linux indexes XRC SRQs and RMPs together by SRQN, without the
// firmware object kind: independently allocating from one in each pool aliases
// the driver table and prevents either resource from being safely torn down.
// Each model owns allocation and lifetime within these inclusive ranges.
func ReservedReceiveIDs(kind uint16) (first, last uint32) {
	switch kind {
	case 0x705:
		return 1, 2 // XRC SRQ
	case 0x90c:
		return 3, 4 // RMP
	default:
		return 0, 0
	}
}
