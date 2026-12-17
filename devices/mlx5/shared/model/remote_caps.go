// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import "encoding/binary"

// Maximum capabilities belong to the configured host slot and are available
// before its frontend boots. Current capabilities require an authenticated host
// observation. Neither path substitutes the ECPF profile or accesses host DMA.
func (m *Model) remoteCapabilities(in, out []byte) error {
	if !m.embedded || len(in) != 16 || !allZero(in[4:6]) || in[8] != 0x80 || in[9] != 0 || !allZero(in[10:]) {
		out[0] = 3
		return nil
	}
	modifier := binary.BigEndian.Uint16(in[6:8])
	if modifier>>1 != 0 && modifier>>1 != 4 && modifier>>1 != 0x20 {
		out[0] = 2
		return nil
	}
	// Stock ECPF eswitch init queries host MAX before granting ENABLE_HCA.
	// Requiring a live host here creates a bootstrap dependency.
	if modifier&1 == 0 {
		caps := m.hostMaximumCaps()
		if modifier>>1 == 4 {
			caps = roceCapabilities()
		}
		if modifier>>1 == 0x20 {
			caps = m.general2Caps()
		}
		copy(out[16:], caps[:])
		return nil
	}
	if !m.remoteVportPresent {
		out[0] = 5
		return nil
	}
	if !m.remoteVport.CapsValid {
		out[0] = 4
		return nil
	}
	caps := m.remoteVport.CurrentCaps
	if modifier>>1 == 4 {
		// RoCE geometry is immutable and shared by host and ECPF. Current
		// queries still require the authenticated, enabled host above.
		caps = roceCapabilities()
	}
	if modifier>>1 == 0x20 {
		if get(m.remoteVport.MaximumCaps[:], "cmd_hca_cap", "hca_cap_2") == 0 {
			out[0] = 2
			return nil
		}
		caps = m.remoteVport.CurrentCaps2
		m.introspectionCaps(caps[:])
	}
	copy(out[16:], caps[:])
	return nil
}

// roceCapabilities describes the transport geometry implemented by every PF.
// This group has no SET_HCA_CAP mutation or function-specific identity.
func roceCapabilities() [256]byte {
	var caps [256]byte
	set(caps[:], "roce_cap", "l3_type", 0x06)   // IPv4 and IPv6.
	set(caps[:], "roce_cap", "roce_version", 5) // Version encodings 0 (v1) and 2 (v2).
	set(caps[:], "roce_cap", "r_roce_dest_udp_port", 4791)
	set(caps[:], "roce_cap", "roce_address_table_size", 128)
	return caps
}
