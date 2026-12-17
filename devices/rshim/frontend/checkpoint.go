// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package frontend

import (
	"encoding/json"
	"fmt"
	"github.com/NVIDIA/vmctl/devices/rshim/model"
)

type dmaCheckpoint struct {
	Descriptor, Accepted       [3]uint64
	Session, Completed, Status uint64
}
type frontendCheckpoint struct {
	Board json.RawMessage
	DMA   dmaCheckpoint
}

func (f *Frontend) Serialize() (json.RawMessage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fault != nil {
		return nil, f.fault
	}
	b, err := f.board.Serialize()
	if err != nil {
		return nil, err
	}
	f.syncDMASession()
	d := f.dma
	return json.Marshal(frontendCheckpoint{b, dmaCheckpoint{[3]uint64{d.descriptor.address, d.descriptor.length, d.descriptor.session}, [3]uint64{d.accepted.address, d.accepted.length, d.accepted.session}, d.session, d.completed, d.status}})
}
func (f *Frontend) Deserialize(data json.RawMessage) error {
	var s frontendCheckpoint
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	// Validate into a temporary model before replacing the live board. Runtime
	// DMA and notifier handles remain bound to this freshly constructed frontend.
	temporary := model.New("checkpoint validation")
	if err := temporary.Deserialize(s.Board); err != nil {
		return err
	}
	d := s.DMA
	if d.Session != 0 && d.Session != temporary.Session() {
		return fmt.Errorf("RShim DMA checkpoint session does not match its board")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.board.Deserialize(s.Board); err != nil {
		return err
	}
	f.dma = dmaState{descriptor: dmaDescriptor{d.Descriptor[0], d.Descriptor[1], d.Descriptor[2]}, accepted: dmaDescriptor{d.Accepted[0], d.Accepted[1], d.Accepted[2]}, session: d.Session, completed: d.Completed, status: d.Status}
	f.fault, f.reported = nil, false
	return nil
}
