// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

// The bounded uplink profile describes the local Ethernet port, not a VHCA.
// It has no NIC address filters, GUIDs, RoCE enable or event subscription state.
// State queries continue to use the dedicated uplink op_mod=2 selector.
func (m *Model) uplinkNICQuery(op uint16, in, out []byte) error {
	if op != 0x754 {
		out[0] = 2
		return nil
	}
	if len(in) != 16 || !allZero(in[4:8]) || in[9] != 0 || in[12] > 2 || !allZero(in[13:]) {
		out[0] = 3
		return nil
	}
	stride := 8
	if in[12] == 2 {
		stride = 4
	}
	if (len(out)-272)%stride != 0 {
		out[0] = 3
		return nil
	}
	clear(out[16:])
	ctx := out[16:272]
	set(ctx, "nic_vport_context", "mtu", uint64(m.port.mtu))
	copy(ctx[246:252], m.port.mac[:])
	set(ctx, "nic_vport_context", "allowed_list_type", uint64(in[12]))
	return nil
}
