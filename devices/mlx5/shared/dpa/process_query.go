// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import "encoding/binary"

// QueryProcess reports owned runtime resources in the public DPA_PROCESS query
// layout. Field identities are present in the public FlexIO SDK's DWARF type
// mlx5_ifc_dpa_process_obj_bits. Status zero means no process error, not ACTIVE.
// Exited processes remain queryable until destruction so the host sees status.
func (p *Processes) QueryProcess(owner uint16, id Handle, out []byte) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, err := p.lookup(owner, id); err != nil {
		return err
	}
	entry := p.entries[id]
	if len(out) < 272 || entry.heap == nil || !entry.hasImage {
		return ErrRange
	}
	clear(out[:272])
	out[27] = entry.status
	binary.BigEndian.PutUint32(out[28:], entry.heap.dumemID)
	binary.BigEndian.PutUint64(out[56:], entry.heap.base)
	binary.BigEndian.PutUint64(out[64:], entry.codeBase)
	if selected := entry.defaultWindow; selected.selected {
		if binding, ok := entry.windows[selected.id]; ok && binding.generation == selected.generation {
			binary.BigEndian.PutUint32(out[72:], uint32(selected.id))
		}
	}
	if selected := entry.defaultOutbox; selected.selected {
		if binding, ok := entry.outboxes[selected.id]; ok && binding.generation == selected.generation {
			binary.BigEndian.PutUint32(out[104:], uint32(selected.id))
		}
	}
	return nil
}
