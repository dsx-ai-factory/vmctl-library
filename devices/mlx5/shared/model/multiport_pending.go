// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/command"
)

type pendingPeerCommand struct {
	pending    *command.Pending
	descriptor *[commandStride]byte
	eqs        uint32
}

// PollMultiportCommands finishes commands using their original DMA snapshots.
func (m *Model) PollMultiportCommands() error {
	for address, p := range m.pendingPeerCommands {
		done, err := p.pending.Resume()
		if !done {
			continue
		}
		delete(m.pendingPeerCommands, address)
		status := byte(0)
		if err != nil {
			status = 6
		}
		if completeErr := m.complete(address, p.descriptor, status); completeErr != nil {
			return completeErr
		}
		var data [32]byte
		binary.BigEndian.PutUint32(data[:4], uint32(1)<<uint((address-m.queue)/commandStride))
		for id := byte(1); id <= 32; id++ {
			if eq := m.eqs[id]; eq != nil && p.eqs&(uint32(1)<<(id-1)) != 0 {
				if emitErr := m.emitEvent(eq, 0x0a, 0, data); emitErr != nil {
					return emitErr
				}
			}
		}
		if err != nil {
			return err
		}
	}
	return nil
}
