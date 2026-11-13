// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: Apache-2.0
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
	if modifier>>1 != 0 && modifier>>1 != 0x20 {
		out[0] = 2
		return nil
	}
	// Stock ECPF eswitch init queries host MAX before granting ENABLE_HCA.
	// Requiring a live host here creates a bootstrap dependency.
	if modifier&1 == 0 {
		caps := m.hostMaximumCaps()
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
	if modifier>>1 == 0x20 {
		if get(m.remoteVport.MaximumCaps[:], "cmd_hca_cap", "hca_cap_2") == 0 {
			out[0] = 2
			return nil
		}
		caps = m.remoteVport.CurrentCaps2
	}
	copy(out[16:], caps[:])
	return nil
}
