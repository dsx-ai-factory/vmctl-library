// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package management

import (
	"context"
	"encoding/binary"

	"github.com/NVIDIA/vmctl/devices/mlx5/control"
)

// Handle executes a validated client request at the primary DPU authority. Caller
// role must come from the authenticated peer membership, never from client-controlled payload.
func Handle(ctx context.Context, store *control.Store, role control.Role, request Frame) (Frame, error) {
	response := request
	response.SetReply()
	reg, method, data, valid := RegisterRequest(response[24:])
	status := byte(7)
	if valid && (role == control.Host || role == control.DPU) {
		var err error
		status, err = access(ctx, store, role, reg, method == 2, data)
		if err != nil {
			return Frame{}, err
		}
	}
	response[24+2] = status
	response[24+6] |= 0x80
	return response, nil
}

// Supported reports whether reg is a management register this authority
// executes. Other register IDs stay with the PCI function's own model.
func Supported(reg uint16) bool {
	switch reg {
	case 0x907f, 0x9060, 0x9061, 0x9062, 0x9063, 0x9064, 0x9033, 0x9034, 0x904a, 0x9020, 0x9030, 0x9024, 0x9025, 0x9028:
		return true
	}
	return false
}

// Access executes one register GET or SET at the authority, as Handle does
// for an ICMD mailbox. data is the register in its big-endian wire format and
// is updated in place. The returned byte is the register status.
func Access(ctx context.Context, store *control.Store, role control.Role, reg uint16, write bool, data []byte) (byte, error) {
	if role != control.Host && role != control.DPU {
		return 7, nil
	}
	return access(ctx, store, role, reg, write, data)
}

func access(ctx context.Context, store *control.Store, role control.Role, reg uint16, write bool, data []byte) (byte, error) {
	// GET methods never write NV state. Unsupported registers/methods are
	// explicit protocol errors, not successful zero-filled responses.
	switch reg {
	case 0x907f, 0x9060, 0x9061, 0x9062, 0x9063, 0x9064:
		return componentRegister(role, reg, write, data), nil
	case 0x9033: // MNVIA: invalidate all saved configuration, SET only.
		if !write {
			return 6, nil
		}
		// Target 0 is ALL; bits 4..8 identify the writer. Other fields
		// are reserved (mstflint reg_access_hca_mnvia_reg_ext).
		if len(data) != 8 || binary.BigEndian.Uint32(data)&^uint32(0x1f0) != 0 || binary.BigEndian.Uint32(data[4:]) != 0 {
			return 7, nil
		}
		return store.ResetNVConfig(ctx, role)
	case 0x9025: // MNVDI: invalidate one TLV's next-boot value, SET only.
		if !write {
			return 6, nil
		}
		// The NV header (length 0, no data) and the TLV type; the rest is
		// reserved (mstflint tools_open_mnvdi).
		if len(data) != 12 {
			return 7, nil
		}
		header := binary.BigEndian.Uint32(data)
		kind := binary.BigEndian.Uint32(data[4:])
		if header&0x1ff != 0 || header>>22&3 != 0 || binary.BigEndian.Uint32(data[8:]) != 0 {
			return 7, nil
		}
		if otherHost(kind) {
			return 7, nil
		}
		return store.InvalidateNVConfig(ctx, role, kind)
	case 0x9028: // MFRL: reset levels for mlxfwreset query, status and reset.
		rescan := false
		if !write && len(data) == mfrlSize {
			var err error
			if rescan, err = store.PCIRescanRequired(ctx); err != nil {
				return 0, err
			}
		}
		return mfrl(write, rescan, data), nil
	case 0x9034: // MNVGC
		if write {
			return 6, nil
		}
		if len(data) != 16 {
			return 7, nil
		}
		clear(data)
		// nvda_read_factory_settings and nvda_read_current_settings.
		value := uint32(1 | 2)
		if role == control.DPU {
			value |= 4
		}
		binary.BigEndian.PutUint32(data, value)
	case 0x904a: // MMHI
		if write {
			return 6, nil
		}
		if len(data) != 128 {
			return 7, nil
		}
		clear(data)
		if role == control.DPU {
			binary.BigEndian.PutUint32(data[4:], 1)
		}
		binary.BigEndian.PutUint32(data[8:], 3)
	case 0x9020: // MGIR
		if write {
			return 6, nil
		}
		if len(data) != 160 {
			return 7, nil
		}
		configuration, err := store.Configuration(ctx)
		if err != nil {
			return 0, err
		}
		clear(data)
		binary.BigEndian.PutUint32(data, 0x214)
		binary.BigEndian.PutUint32(data[4:], 2<<16) // MGIR num_ports: both physical uplinks.
		binary.BigEndian.PutUint32(data[8:], 0x214)
		// MGIR manufacturing_base_mac occupies bytes 18 through 23.
		mac := configuration.MAC(0)
		copy(data[18:24], mac[:])
		copy(data[48:64], "VMCTL_SOFTWARE")
	case 0x9030: // MNVQC
		if write {
			return 6, nil
		}
		if len(data) != 8 {
			return 7, nil
		}
		kind := binary.BigEndian.Uint32(data)
		// support_rd and support_wr are bits 0 and 1; version is bits 4..7
		// (mstflint reg_access_hca_mnvqc_reg_ext).
		binary.BigEndian.PutUint32(data[4:], control.NVSupport(kind)|control.NVVersion(kind)<<4)
	case 0x9024: // MNVDA
		if len(data) < 12 {
			return 7, nil
		}
		header := binary.BigEndian.Uint32(data)
		length := int(header & 0x1ff)
		kind := binary.BigEndian.Uint32(data[4:])
		if length == 0 || length%4 != 0 || length > 256 || 12+length > len(data) {
			return 7, nil
		}
		if otherHost(kind) {
			return 7, nil
		}
		mode := (header >> 22) & 3
		// MNVDA access modes are NEXT=0, CURRENT=1, FACTORY=2.
		if mode == 3 || write && mode != 0 {
			return 7, nil
		}
		var out []byte
		var status byte
		var err error
		switch {
		case mode == 2 || mode == 1 && kind == control.NVInternalCPU:
			// The modeled CPU remains embedded; pending NV writes do not
			// change that active profile. Its current value equals the
			// factory profile.
			out, status, err = store.NVConfig(ctx, role, kind, false, true, data[12:12+length])
		case mode == 1:
			out, status, err = store.NVCurrentConfig(ctx, role, kind, data[12:12+length])
		default:
			out, status, err = store.NVConfig(ctx, role, kind, write, false, data[12:12+length])
		}
		if err != nil || status != 0 {
			return status, err
		}
		// MFT normally supplies a 256-byte GET buffer. Return the stored
		// TLV's actual length while preserving the caller's header fields.
		binary.BigEndian.PutUint32(data, header&^0x1ff|uint32(len(out)&0x1ff))
		clear(data[12:])
		copy(data[12:], out)
	default:
		return 4, nil
	}
	return 0, nil
}

// otherHost reports whether kind is a class-7 (host) TLV that selects a host
// other than host 0. Only our single external host is addressable. The DPU
// has no second, independent host privilege TLV.
func otherHost(kind uint32) bool {
	return kind>>24 == 7 && kind&0x00fc0000 != 0
}
