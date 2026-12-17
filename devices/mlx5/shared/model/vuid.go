// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"fmt"
)

// VUIDs identify the configured board and PCI function, never mutable port
// addresses. The board GUID already survives reset and snapshot restore.
func (m *Model) hasVUID() bool {
	return !m.connectX9 && m.sf == nil && m.deviceGUID != 0
}

// queryVUID implements the single-function QUERY_VUID mailbox. A manager can
// describe its paired host slot and observed VFs; a VF can describe only itself.
// Identity discovery grants no memory or configuration access to that function.
func (m *Model) queryVUID(in, out []byte) error {
	if !m.enabled {
		m.resourceFailure(out, 4)
		return nil
	}
	if !m.hasVUID() {
		m.resourceFailure(out, 2)
		return nil
	}
	if len(in) != 16 || len(out) < 192 || !allZero(in[4:12]) || !allZero(in[12:14]) {
		m.resourceFailure(out, 3)
		return nil
	}
	uid := binary.BigEndian.Uint16(in[2:4])
	if uid != 0 && !m.userContexts[uid] {
		m.resourceFailure(out, 5)
		return nil
	}
	id := binary.BigEndian.Uint16(in[14:16])
	caps := m.maximumCaps()
	own := uint16(get(caps[:], "cmd_hca_cap", "vhca_id"))
	host := uint16(1 + 2*uint16(m.plane))
	vfBase := uint16(16 + 64*uint16(m.plane))
	function := uint16(0)
	embedded := false
	switch {
	case id == own:
		embedded = m.embedded
		if m.parent != nil {
			function = m.function
		}
	case m.parent == nil && m.embedded && m.eswitchManager && id == host && m.hostFactoryMAC != [6]byte{}:
		// The configured host slot exists even before its driver is enabled.
	case m.parent == nil && id > vfBase && id <= vfBase+MaxVFs:
		function = id - vfBase
		if m.embedded {
			view := m.vfVports[function]
			if !m.eswitchManager || function > m.remoteVFCount || view == nil || !view.present {
				m.resourceFailure(out, 5)
				return nil
			}
		} else if function > m.vfLimit || !m.vfEnabled[function-1] || m.vfs[function-1] == nil {
			m.resourceFailure(out, 5)
			return nil
		}
	default:
		m.resourceFailure(out, 5)
		return nil
	}
	// Match the software board serial used by PCI VPD. D1 distinguishes the
	// embedded endpoint from its host PF; F selects the physical PCI plane.
	domain := 0
	if embedded {
		domain = 1
	}
	vuid := fmt.Sprintf("VM%012XMLNXS0D%dF%d", m.deviceGUID, domain, m.plane)
	if function != 0 {
		vuid += fmt.Sprintf("VF%d", function-1)
	}
	binary.BigEndian.PutUint16(out[62:64], 1)
	copy(out[64:192], vuid)
	return nil
}
