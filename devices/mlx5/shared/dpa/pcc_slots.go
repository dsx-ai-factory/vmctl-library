// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

// PCCSlot retains one public probe configuration. Presence is distinct from a
// zero-valued normal-mode configuration, which is a valid configured slot.
type PCCSlot struct {
	Present       bool
	Mode          byte
	Configuration uint64
}

// PCCSlots collects the public create/modify probe-slot batch. It carries no
// process state: only the adapter can establish PCC readiness and ownership.
// The caller serializes access on its resource event loop.
type PCCSlots struct{ slots [8]PCCSlot }

func (s *PCCSlots) Snapshot() [8]PCCSlot { return s.slots }

// Apply preserves other slots. For control0, commit must validate and install
// the complete candidate atomically, returning an error without side effects
// on failure. Control3 only records the slot; no activation is inferred.
// Neither the callback nor callers receive mutable aliases of stored state.
func (s *PCCSlots) Apply(control, slot, mode byte, configuration uint64, commit func([8]PCCSlot) error) error {
	if slot >= 8 || mode > 2 || control != 0 && control != 3 {
		return ErrRange
	}
	switch mode {
	case 0:
		if configuration & ^(uint64(0x001fff01)<<32) != 0 {
			return ErrRange
		}
	case 2:
		if configuration & ^(uint64(0x0000ff0f)<<32) != 0 {
			return ErrRange
		}
	}
	candidate := s.slots
	candidate[slot] = PCCSlot{Present: true, Mode: mode, Configuration: configuration}
	if control == 0 {
		if commit == nil {
			return ErrPermission
		}
		if err := commit(candidate); err != nil {
			return err
		}
	}
	s.slots = candidate
	return nil
}
