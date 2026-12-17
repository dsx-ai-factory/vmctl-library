// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

// Package mpesw implements the bounded multiport-eswitch LAG command lifecycle.
// The wire layouts are mlx5_ifc_{create,query,destroy}_lag from Linux v7.0.
// Advertising the feature and transferring packets require a separate backend.
package mpesw

import "encoding/binary"

const (
	Create       = 0x840
	Modify       = 0x841
	Query        = 0x842
	Destroy      = 0x843
	CreateVport  = 0x844
	DestroyVport = 0x845
)

// Backend runs on the owning frontend's event thread. It must operate through
// peer messages, without blocking or accessing another frontend's guest DMA.
// Activate succeeds only when both PFs can execute shared-FDB forwarding;
// failed operations must leave the previously active forwarding state intact.
// Reset always revokes forwarding, even after a peer disconnects.
type Backend interface {
	Ready() bool
	Activate(nativeFDB bool) byte
	Deactivate() byte
	Reset()
}

// Controller owns one kernel-created multiport LAG. The native attachment must
// authorize its command issuer before calling Command. Read-only queries may
// come from a separately authorized userspace context.
type Controller struct {
	vportActive bool
	backend     Backend
	active      bool
	nativeFDB   bool
}

func New(backend Backend) *Controller { return &Controller{backend: backend} }

func (c *Controller) Reset() {
	c.active, c.nativeFDB, c.vportActive = false, false, false
	if c.backend != nil {
		c.backend.Reset()
	}
}

// Command returns a firmware status, preserving state on malformed requests.
// Only MPESW port selection (2) is supported. Bonding, hash selection, affinity
// modification remain unsupported. Vport LAG requires the coordinated NIC backend.
func (c *Controller) Command(op uint16, in, out []byte) byte {
	if op < Create || op > DestroyVport {
		return 2
	}
	if len(in) != 16 {
		return 0x50
	}
	if len(out) < 16 {
		return 0x51
	}
	if binary.BigEndian.Uint16(in[:2]) != op || !zero(in[4:8]) {
		return 3
	}
	if op != Query && !zero(in[2:4]) {
		return 3
	}
	if op == Modify {
		return 2
	}
	if op == Create {
		// lagc: native FDB at bit0; port_select_mode at bits21..23.
		// lag_state, active_port, TX affinity and reserved bits are not input
		// controls for the MPESW subset implemented here.
		if in[8]&0x7f != 0 || in[9] != 0 || in[10] != 2 || !zero(in[11:]) {
			return 3
		}
	} else if !zero(in[8:]) {
		return 3
	}
	if c.backend == nil {
		return 2
	}
	if !c.backend.Ready() {
		c.Reset()
		return 4
	}
	// Coordinated backends revoke mode independently on peer reset. A recovered
	// transport must not make cached controller state active again.
	if state, ok := c.backend.(interface{ Active() bool }); ok && c.active && !state.Active() {
		c.active, c.nativeFDB, c.vportActive = false, false, false
	}
	switch op {
	case Create:
		if c.active {
			return 6
		}
		native := in[8]&0x80 != 0
		if status := c.backend.Activate(native); status != 0 {
			return status
		}
		c.active, c.nativeFDB = true, native
	case Query:
		clear(out[8:16])
		if c.active {
			if c.nativeFDB {
				out[8] = 0x80
			}
			out[10], out[11] = 2, 1 // port_select_mode=MPESW, lag_state=active.
		}
	case Destroy:
		if c.vportActive {
			return 6
		}
		if !c.active {
			return 5
		}
		if status := c.backend.Deactivate(); status != 0 {
			return status
		}
		c.active, c.nativeFDB, c.vportActive = false, false, false
	case CreateVport, DestroyVport:
		b, ok := c.backend.(interface {
			ActivateVport() byte
			DeactivateVport() byte
			VportActive() bool
		})
		if !ok {
			return 2
		}
		if !c.active {
			return 4
		}
		if op == CreateVport {
			if c.vportActive {
				return 6
			}
			if status := b.ActivateVport(); status != 0 {
				return status
			}
			c.vportActive = true
		} else {
			if !c.vportActive {
				return 5
			}
			if status := b.DeactivateVport(); status != 0 {
				return status
			}
			c.vportActive = false
		}
	}
	return 0
}

func zero(b []byte) bool {
	for _, v := range b {
		if v != 0 {
			return false
		}
	}
	return true
}

// CheckpointActive reports whether saved LAG execution needs a state codec.
func (c *Controller) CheckpointActive() bool { return c.active || c.vportActive }
