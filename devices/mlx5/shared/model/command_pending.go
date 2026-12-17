// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"errors"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/command"
	"time"
)

// Only the 16-byte LAG lifecycle can defer. Retain the original inline request,
// descriptor and EQ eligibility, without retaining a guest mailbox/DMA address.
type pendingCommand struct {
	address, queue uint64
	descriptor     [commandStride]byte
	completionEQs  uint32
	eqs            [32]*eventQueue
	deadline       time.Time
}

func (m *Model) cancelPendingCommand() {
	if m.pendingCommand == nil {
		return
	}
	m.pendingCommand = nil
	if m.multiport != nil {
		m.multiport.Reset()
	}
}
func (m *Model) pollPendingCommand(now time.Time) error {
	p := m.pendingCommand
	if p == nil {
		return nil
	}
	var descriptor [commandStride]byte
	if err := m.memory.Read(p.address, descriptor[:]); err != nil {
		m.cancelPendingCommand()
		return dmaFailure("read deferred command descriptor", err)
	}
	// Never release or DMA into an entry the driver reused, modified or abandoned.
	if m.queue != p.queue || descriptor != p.descriptor {
		m.cancelPendingCommand()
		return nil
	}
	if !now.Before(p.deadline) {
		m.cancelPendingCommand()
		clear(descriptor[32:48])
		m.resourceFailure(descriptor[32:48], 4)
		return m.finishCommand(p.address, &descriptor, 0, p.completionMask(m))
	}
	status, err := m.command(&descriptor)
	if errors.Is(err, command.ErrPending) {
		return nil
	}
	m.pendingCommand = nil
	if err != nil {
		if m.multiport != nil {
			m.multiport.Reset()
		}
		return errors.Join(err, m.complete(p.address, &descriptor, 6))
	}
	err = m.finishCommand(p.address, &descriptor, status, p.completionMask(m))
	if err != nil && m.multiport != nil {
		m.multiport.Reset()
	}
	return err
}

func (p *pendingCommand) completionMask(m *Model) uint32 {
	var mask uint32
	for i, eq := range p.eqs {
		if eq != nil && m.eqs[byte(i+1)] == eq {
			mask |= p.completionEQs & (uint32(1) << i)
		}
	}
	return mask
}
