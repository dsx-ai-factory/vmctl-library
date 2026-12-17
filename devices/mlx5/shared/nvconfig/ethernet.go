// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package nvconfig

import (
	"encoding/binary"
)

const LinkPort1 uint32 = 0x01010012
const LinkPort2 uint32 = 0x01020012

// EthernetOnlyLink is the fixed two-port Ethernet profile. It advertises no
// PHY, breakout, VF geometry, congestion control or hardware load balancing.
func EthernetOnlyLink(kind uint32) ([]byte, bool) {
	if kind != LinkPort1 && kind != LinkPort2 {
		return nil, false
	}
	p := make([]byte, 4)
	binary.BigEndian.PutUint32(p, 2<<2)
	return p, true
}

// FixedEthernetRegister accepts only the model's existing immutable setting.
// Unknown TLVs remain unhandled so another device-owned authority may answer.
func FixedEthernetRegister(allowWrite bool, id uint16, write bool, data []byte) (byte, bool) {
	return FixedRegister(allowWrite, id, write, data, func(kind uint32) (FixedProfile, bool) {
		p, ok := EthernetOnlyLink(kind)
		return FixedProfile{p, true}, ok
	})
}
