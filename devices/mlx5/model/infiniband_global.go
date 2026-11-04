// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"encoding/binary"
	"fmt"

	"github.com/nvidia-dev/vmctl/devices/mlx5/ib/transport"
)

func (m *Model) infiniBandGIDs() [][16]byte {
	p := m.ib.port.Snapshot()
	gids := make([][16]byte, 0, len(p.GUIDs))
	for _, guid := range p.GUIDs {
		if guid != 0 {
			var gid [16]byte
			binary.BigEndian.PutUint64(gid[:8], p.SubnetPrefix)
			binary.BigEndian.PutUint64(gid[8:], guid)
			gids = append(gids, gid)
		}
	}
	return gids
}

func (m *Model) syncInfiniBandGIDs() { m.ib.engine.SetGIDs(m.infiniBandGIDs()) }

func (m *Model) localInfiniBandGID(gid [16]byte) bool {
	for _, local := range m.infiniBandGIDs() {
		if gid == local {
			return true
		}
	}
	return false
}

// GIDs select the local endpoint or the one authenticated cable peer. A zero
// DLID is permitted for global paths; the receiver still must own the DGID.
// Never let an unrelated DGID fall back to local delivery through a local LID.
func (m *Model) resolveInfiniBandGlobalRoute(route *transport.GlobalRoute, index uint16, lid *uint16) error {
	if !route.Present {
		return route.Validate()
	}
	source, err := m.ib.port.GID(index)
	if err != nil {
		return err
	}
	route.SourceGID = source
	if err := route.Validate(); err != nil {
		return err
	}
	localLID := m.ib.port.Snapshot().LID
	local := m.localInfiniBandGID(route.DestinationGID)
	if *lid == 0xffff || local && *lid != 0 && *lid != localLID || !local && *lid != 0 && *lid == localLID {
		return ibFailure("InfiniBand global destination GID and LID disagree", fmt.Errorf("destination GID %x destination LID %#04x local LID %#04x", route.DestinationGID, *lid, localLID))
	}
	if local {
		*lid = localLID
	}
	return nil
}

// ADS offsets follow the stock mlx5 QPC primary address path. Its 128-bit RGID
// is copied as bytes; getField deliberately supports scalar fields only.
func (m *Model) configureInfiniBandPath(ctx []byte, next *transport.QPConfig) error {
	next.DestinationLID = uint16(getField(ctx, wireField{0xf0, 16}))
	next.Route = transport.GlobalRoute{}
	if next.Type == transport.UD {
		return nil
	}
	next.Route.ServiceLevel = uint8(getField(ctx, wireField{0x1e4, 4}))
	next.Route.Present = getField(ctx, wireField{0xe8, 1}) != 0
	if !next.Route.Present {
		return nil
	}
	next.Route.HopLimit = uint8(getField(ctx, wireField{0x118, 8}))
	next.Route.TrafficClass = uint8(getField(ctx, wireField{0x124, 8}))
	next.Route.FlowLabel = uint32(getField(ctx, wireField{0x12c, 20}))
	copy(next.Route.DestinationGID[:], ctx[40:56])
	return m.resolveInfiniBandGlobalRoute(&next.Route, uint16(getField(ctx, wireField{0x108, 8})), &next.DestinationLID)
}
