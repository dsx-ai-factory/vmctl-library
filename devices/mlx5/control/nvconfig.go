// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package control

import (
	"bytes"
	"context"
	"encoding/binary"
	"maps"

	"github.com/NVIDIA/vmctl/devices/mlx5/internal/limits"
)

const (
	// NVWriteDenied is the register protocol's method-not-supported status:
	// SET is unavailable to this caller or for this read-only TLV.
	NVWriteDenied byte = 6

	NVHostPrivilege uint32 = 0x07000083
	NVInternalCPU   uint32 = 0x0000000c
	NVGlobalPCI     uint32 = 0x00000080
	NVGlobalPCICap  uint32 = 0x00000081

	// hostPrivilegeLimited is the real mstprivhost protocol's LIMITED bit:
	// mode is ZeroTrust whenever it is set, PRIVILEGED otherwise.
	hostPrivilegeLimited uint32 = 0x10000000
	// hostPrivilegeRestrictionMask covers mstprivhost's four independent
	// per-function restriction bits (disable_port_owner, disable_counter_rd,
	// disable_tracer, disable_rshim). The real DPF dpuagent always sets all
	// four alongside hostPrivilegeLimited; this model accepts them without
	// yet enforcing their individual hardware behavior.
	hostPrivilegeRestrictionMask uint32 = 0x0f
)

// NVConfig owns the supported MFT nonvolatile TLVs. The host privilege TLV
// uses the existing mode authority, rather than a second privilege-state copy.
// Status values are management register protocol outcomes; storage errors must
// propagate to the backend and must never become a successful hardware reply.
func (s *Store) NVConfig(ctx context.Context, role Role, kind uint32, write, factory bool, data []byte) ([]byte, byte, error) {
	return s.nvConfig(ctx, role, kind, write, factory, false, data)
}

// NVCurrentConfig reads the value a TLV had when the device firmware last
// started (MNVDA's CURRENT access mode), rather than the next-boot value. MFT
// compares the two to list pending changes: mlxconfig q shows them and
// mlxfwreset status reports a reset only for the TLVs that differ. Settings
// that take effect immediately (host privilege, parameter-owned PCI) and the
// read-only records read the same as next boot.
func (s *Store) NVCurrentConfig(ctx context.Context, role Role, kind uint32, data []byte) ([]byte, byte, error) {
	return s.nvConfig(ctx, role, kind, false, false, true, data)
}

// ApplyNVConfig makes the saved next-boot configuration the current one, as a
// firmware start does. The primary DPU authority calls it when it starts.
func (s *Store) ApplyNVConfig(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.available(ctx); err != nil {
		return err
	}
	if s.state.Current != nil && maps.EqualFunc(s.state.Current, s.state.NV, bytes.Equal) {
		return nil
	}
	next := s.copyState()
	next.Current = maps.Clone(s.state.NV)
	return s.commit(next)
}

func (s *Store) nvConfig(ctx context.Context, role Role, kind uint32, write, factory, current bool, data []byte) ([]byte, byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.available(ctx); err != nil {
		return nil, 0, err
	}

	if role != Host && role != DPU {
		return nil, 7, nil
	}
	if write && factory {
		return nil, NVWriteDenied, nil
	}
	state := s.state.Snapshot
	if kind == NVHostPrivilege {
		if len(data) < 4 || write && len(data) != 4 {
			return nil, 7, nil
		}
		if write {
			if role != DPU {
				return nil, NVWriteDenied, nil
			}
			value := binary.BigEndian.Uint32(data)
			// Only the LIMITED bit and the known per-function restriction
			// bits are accepted; anything else is an unmodeled hardware
			// behavior request.
			if value&^(hostPrivilegeLimited|hostPrivilegeRestrictionMask) != 0 {
				return nil, 7, nil
			}
			mode := TrustedHost
			if value&hostPrivilegeLimited != 0 {
				mode = ZeroTrust
			}
			if s.state.ParameterControlled && mode != state.Mode {
				return nil, NVWriteDenied, nil
			}
			response, err := s.handle(role, Request{Operation: SetMode, ID: 1, Generation: state.Generation, Mode: mode})
			if err != nil {
				return nil, 0, err
			}
			if response.Status != OK {
				return nil, 1, nil
			}
			state = response.Snapshot
		}
		out := make([]byte, 4)
		if (!factory || s.state.ParameterControlled) && state.Mode == ZeroTrust {
			binary.BigEndian.PutUint32(out, 0x10000000)
		}
		return out, 0, nil
	}
	var defaults []byte
	switch kind {
	case NVBaseMACGUID, NVBaseMACGUIDCap:
		if write {
			return nil, NVWriteDenied, nil
		}
		if kind == NVBaseMACGUID {
			// tools_open_nv_base_mac_guid: two big-endian MAC words,
			// followed by an unused GUID. The board owns this identity.
			defaults = make([]byte, 16)
			mac := s.configuration().MAC(0)
			copy(defaults[2:8], mac[:])
		} else {
			// Reserve the complete function-address suffix for this board.
			// GUID support is not advertised by the Ethernet-only model.
			defaults = make([]byte, 8)
			binary.BigEndian.PutUint32(defaults, 1<<31)
			binary.BigEndian.PutUint32(defaults[4:], 256)
		}
	case NVInternalCPU:
		if write && role != DPU {
			return nil, NVWriteDenied, nil
		}
		defaults = make([]byte, 16)
		binary.BigEndian.PutUint32(defaults, 1)
	case NVGlobalPCI:
		defaults = globalPCIDefaults()
	case NVGlobalPCICap:
		if write {
			return nil, NVWriteDenied, nil
		}
		defaults = make([]byte, 20)
		binary.BigEndian.PutUint32(defaults, 1<<31|1<<28|1<<26|1<<14|1<<13)
		binary.BigEndian.PutUint32(defaults[4:], 0x98010000|limits.MaxVFs)
		binary.BigEndian.PutUint32(defaults[8:], 228<<12)
	default:
		defaults = nvProfile(kind)
		if defaults == nil {
			return nil, 4, nil
		}
		if write && NVSupport(kind)&2 == 0 {
			return nil, NVWriteDenied, nil
		}
	}
	if len(data) < len(defaults) || write && len(data) != len(defaults) {
		return nil, 7, nil
	}
	if kind == NVGlobalPCI && s.state.ParameterControlled {
		configured := s.configuration().Effective
		if write {
			if !validNVData(kind, data) {
				return nil, 7, nil
			}
			word := binary.BigEndian.Uint32(data[4:])
			requested := PCISettings{SRIOV: word>>31 != 0, VFs: uint16(word & 0xffff)}
			if requested != configured || role == Host && state.Mode == ZeroTrust {
				return nil, NVWriteDenied, nil
			}
		}
		// Current, next-boot and factory queries share the configured value.
		return bytes.Clone(s.state.NV[NVGlobalPCI]), 0, nil
	}
	if write {
		if role == Host && state.Mode == ZeroTrust {
			return nil, NVWriteDenied, nil
		}
		if !validNVData(kind, data) {
			return nil, 7, nil
		}
		previous, exists := s.state.NV[kind]
		if !exists || !bytes.Equal(previous, data) {
			next := s.copyState()
			next.NV[kind] = bytes.Clone(data)
			next.Generation++
			if err := s.commit(next); err != nil {
				return nil, 0, err
			}
		}
		return append([]byte(nil), data...), 0, nil
	}
	if factory {
		return defaults, 0, nil
	}
	if current && kind == NVGlobalPCI {
		// SR-IOV and the VF count take effect at the host reset that
		// activates them (Activate), not when the firmware starts, so
		// CURRENT reports the active ones.
		out := s.nvApplied(kind, defaults)
		active := s.state.Effective
		word := binary.BigEndian.Uint32(out[4:]) &^ (1<<31 | 0xffff)
		if active.SRIOV {
			word |= 1 << 31
		}
		binary.BigEndian.PutUint32(out[4:], word|uint32(active.VFs))
		return out, 0, nil
	}
	if current {
		return s.nvApplied(kind, defaults), 0, nil
	}
	if stored, ok := s.state.NV[kind]; ok {
		return bytes.Clone(stored), 0, nil
	}
	return defaults, 0, nil
}

// nvApplied returns a copy of the value a TLV had when the firmware last
// started. State written before ApplyNVConfig existed has no record and reads
// the saved value, so nothing reads as pending.
func (s *Store) nvApplied(kind uint32, defaults []byte) []byte {
	applied := s.state.NV
	if s.state.Current != nil {
		applied = s.state.Current
	}
	if data, ok := applied[kind]; ok {
		return bytes.Clone(data)
	}
	return defaults
}

// InvalidateNVConfig discards one TLV's saved next-boot value (MNVDI), so its
// next-boot reads return the default again. mlxconfig set --with_default sends
// it for each TLV whose requested values are all defaults. Callers may
// invalidate only what they may write. When boot parameters own the global
// PCI settings, its next-boot and factory reads both return the configured
// value, so invalidating it succeeds and changes nothing.
func (s *Store) InvalidateNVConfig(ctx context.Context, role Role, kind uint32) (byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.available(ctx); err != nil {
		return 0, err
	}
	if role != Host && role != DPU {
		return 7, nil
	}
	switch kind {
	case NVHostPrivilege, NVBaseMACGUID, NVBaseMACGUIDCap, NVGlobalPCICap:
		// Privilege has its own authority; the rest are read-only.
		return NVWriteDenied, nil
	case NVInternalCPU:
		if role != DPU {
			return NVWriteDenied, nil
		}
	case NVGlobalPCI:
	default:
		if nvProfile(kind) == nil {
			return 4, nil
		}
		if NVSupport(kind)&2 == 0 {
			return NVWriteDenied, nil
		}
	}
	if role == Host && s.state.Snapshot.Mode == ZeroTrust {
		return NVWriteDenied, nil
	}
	if kind == NVGlobalPCI && s.state.ParameterControlled {
		return 0, nil
	}
	if _, exists := s.state.NV[kind]; !exists {
		return 0, nil
	}
	next := s.copyState()
	delete(next.NV, kind)
	next.Generation++
	if err := s.commit(next); err != nil {
		return 0, err
	}
	return 0, nil
}

// ResetNVConfig invalidates saved next-boot configuration. Active mode and
// applied resources remain owned by the runtime control protocol.
func (s *Store) ResetNVConfig(ctx context.Context, role Role) (byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.available(ctx); err != nil {
		return 0, err
	}
	// Reset includes embedded-CPU settings, which hosts cannot write.
	if role != DPU {
		return NVWriteDenied, nil
	}
	if len(s.state.NV) == 0 {
		return 0, nil
	}
	next := s.copyState()
	clear(next.NV)
	if s.state.ParameterControlled {
		next.NV[NVGlobalPCI] = bytes.Clone(s.state.NV[NVGlobalPCI])
	}
	next.Generation++
	if err := s.commit(next); err != nil {
		return 0, err
	}
	return 0, nil
}

// pfLayoutTLVs are the per-PF saved settings that change the PCI functions
// the host enumerates. The model accepts changes only to PF_TOTAL_SF in them.
var pfLayoutTLVs = [...]uint32{NVPFPCI, NVPFPCI | 1<<10}

// PCIRescanRequired reports whether a saved setting that changes the PCI
// functions the host enumerates is not yet applied. Firmware then reports
// MFRL.pci_rescan_required: the PCI functions change when the setting takes
// effect, so the host must enumerate them again.
//
// It uses the same applied values as MNVDA's CURRENT reads, so mlxfwreset
// status sees the rescan only while it also lists the setting as pending:
//   - per-PF layout (PF_TOTAL_SF): pending until the device authority's next
//     start applies it (ApplyNVConfig);
//   - SR-IOV and the VF count: pending until the host reset that activates
//     them (Activate), as on the legacy path. Parameter-controlled devices
//     never have a pending change, because they deny writes of other values.
func (s *Store) PCIRescanRequired(ctx context.Context) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.available(ctx); err != nil {
		return false, err
	}
	if c := s.configuration(); c.Saved != c.Effective {
		return true, nil
	}
	for _, kind := range pfLayoutTLVs {
		defaults := nvProfile(kind)
		if !bytes.Equal(s.nvSaved(kind, defaults), s.nvApplied(kind, defaults)) {
			return true, nil
		}
	}
	return false, nil
}

// nvSaved returns the saved next-boot value of a TLV, or its default when none
// is saved.
func (s *Store) nvSaved(kind uint32, defaults []byte) []byte {
	if data, ok := s.state.NV[kind]; ok {
		return data
	}
	return defaults
}

// globalPCIDefaults is the factory global PCI TLV: SR-IOV enabled, two VFs.
func globalPCIDefaults() []byte {
	data := make([]byte, 12)
	binary.BigEndian.PutUint32(data[4:], 0x80000002)
	return data
}

func validNVData(kind uint32, data []byte) bool {
	switch kind {
	case NVInternalCPU:
		if len(data) != 16 || binary.BigEndian.Uint32(data) > 1 {
			return false
		}
		for _, b := range data[4:] {
			if b != 0 {
				return false
			}
		}
		return true
	case NVGlobalPCI:
		if len(data) != 12 {
			return false
		}
		v := binary.BigEndian.Uint32(data[4:])
		return v & ^uint32(0x9001ffff) == 0 && v&0xffff <= limits.MaxVFs &&
			binary.BigEndian.Uint32(data) & ^uint32(1<<31|1<<28|1<<20|1<<19) == 0 && binary.BigEndian.Uint32(data[8:]) == 0
	}
	return validNVProfile(kind, data)
}
