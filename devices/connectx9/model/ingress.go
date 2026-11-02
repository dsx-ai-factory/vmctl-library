// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package model

import "encoding/binary"

func (m *Model) flowVport(in []byte) (uint16, bool) {
	return 0, in[8] == 0 && in[9] == 0 && binary.BigEndian.Uint16(in[10:12]) == 0 && (in[16] == 0 || in[16] == 1)
}

func (m *Model) eswVportCommand(op uint16, in, out []byte) error {
	minIn, minOut := 16, 272
	if op == 0x753 {
		minIn, minOut = 272, 16
	}
	if len(in) < minIn {
		m.resourceFailure(out, 0x50)
	} else {
		if len(out) < minOut {
			m.resourceFailure(out, 0x51)
		} else {
			if !m.initialized {
				m.resourceFailure(out, 4)
			} else {
				m.resourceFailure(out, 3)
			}
		}
	}
	return nil
}

func validFirmwareFlowCommand(op uint16, in []byte) bool {
	if !allZero(in[4:6]) || !allZero(in[17:21]) {
		return false
	}
	if op == 0x93c {
		if !allZero(in[12:15]) || in[15] != 1 {
			return false
		}
	} else {
		if !allZero(in[12:16]) {
			return false
		}
	}
	switch op {
	case 0x930, 0x93c:
		ctx := in[24:64]
		if len(in) != 64 || ctx[0] > 1 || ctx[2] != 0 || ctx[4] != 0 || !allZero(ctx[8:]) {
			return false
		}
		if op == 0x930 {
			return allZero(in[20:24])
		}
		// MODIFY_FLOW_TABLE may only replace its selected miss action and ID.
		return ctx[1] == 0 && ctx[3] == 0
	case 0x92f, 0x931:
		return len(in) == 64 && allZero(in[24:])
	case 0x933:
		return len(in) == 1024 && allZero(in[24:28]) && allZero(in[32:36]) && allZero(in[40:63]) && allZero(in[576:])
	case 0x934:
		return len(in) == 64 && allZero(in[28:])
	case 0x938:
		return len(in) == 64 && allZero(in[24:32]) && allZero(in[36:])
	case 0x936:
		mask := in[27]
		reserved := allZero(in[24:27])
		// The bounded FDB replication island uses same-level RTC targets.
		count := get(in[64:], "flow_context", "destination_list_size")
		if in[16] == 4 && count >= 2 && count <= 16 {
			reserved = in[24]&0x7f == 0 && allZero(in[25:27])
		}
		return reserved && allZero(in[28:32]) && allZero(in[36:64]) && mask&^byte(7) == 0 && (in[7] == 1 || mask == 0)
	}
	return false
}
