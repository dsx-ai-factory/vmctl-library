// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"errors"
	"fmt"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/introspection"
)

type introspectionBackend interface {
	IntrospectionReady() bool
	ReadIntrospection(uint64, []byte) error
}

func (m *Model) ConfigureIntrospection(backend introspectionBackend) {
	m.releaseIntrospectionCopy()
	m.introspection = backend
}
func (m *Model) introspectionKey() uint32 { return 0xfff00001 + uint32(m.plane)*256 }
func (m *Model) introspectionRole() bool {
	return !m.connectX9 && m.parent == nil && m.sf == nil && m.remoteVFNumber == 0 && m.embedded && m.eswitchManager
}
func (m *Model) introspectionAvailable() bool {
	return m.introspectionRole() && m.introspection != nil && m.introspection.IntrospectionReady()
}
func (m *Model) introspectionCaps(caps []byte) {
	// The physical introspection key is usable only through the paired PF.
	// No SF/VF or sibling plane receives an alias to this key.
	if m.introspectionAvailable() {
		set(caps, "cmd_hca_cap_2", "introspection_mkey", 1)
		set(caps, "cmd_hca_cap_2", "introspection_mkey_value", uint64(m.introspectionKey()))
	}
}

// ReadIntrospectionMemory runs only on the host endpoint's frontend thread.
// Native Memory enforces bus mastering, IOMMU mappings and RAM-only access.
func (m *Model) ReadIntrospectionMemory(address uint64, data []byte) error {
	if m.connectX9 || m.embedded || m.parent != nil || !m.enabled || !m.initialized || !m.functionAvailable() || len(data) == 0 || len(data) > introspection.Chunk || address > ^uint64(0)-uint64(len(data)) {
		return dpa.ErrPermission
	}
	return m.memory.Read(address, data)
}
func (m *Model) readIntrospectionInto(owner uint16, pd, key uint32, address, source uint64, n uint32) error {
	if !m.introspectionAvailable() || n == 0 || n > introspection.MaxRead || source > ^uint64(0)-uint64(n) {
		return dpa.ErrPermission
	}
	plan, err := m.ownedKeyPlan(owner, pd, key, address, uint64(n), true, 0)
	if err != nil {
		return err
	}
	data := make([]byte, n)
	if err := m.introspection.ReadIntrospection(source, data); err != nil {
		if errors.Is(err, introspection.ErrPending) {
			return err
		}
		return fmt.Errorf("%w: %w", dpa.ErrPermission, err)
	}
	offset := 0
	for _, span := range plan {
		end := offset + int(span.Length)
		if err := m.transferOwnedRegisteredMemory(owner, span.Key, span.Address, data[offset:end], true); err != nil {
			return err
		}
		offset = end
	}
	return nil
}
