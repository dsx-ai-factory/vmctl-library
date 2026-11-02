// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package model

import "encoding/binary"

func (m *Model) steeringOwner(in []byte) (uint16, bool) {
	uid := binary.BigEndian.Uint16(in[2:4])
	return uid, uid == 0 || m.userContexts[uid]
}

func (m *Model) kernelTIREntry(from *flowTable, entry *flowEntry, in, dest []byte) bool {
	tir := m.objects[resourceKey{0x900, entry.destination}]
	return from.owner == 0 && from.kind == 0 && tir != nil &&
		tir.owner != 0 && m.userContexts[tir.owner] && validFirmwareFlowCommand(0x936, in) && allZero(dest[4:])
}
func (m *Model) ownedTIREntry(entry *flowEntry) bool {
	if entry == nil || entry.kind != 2 {
		return false
	}
	tir := m.objects[resourceKey{0x900, entry.destination}]
	return tir != nil && tir.owner != 0
}
