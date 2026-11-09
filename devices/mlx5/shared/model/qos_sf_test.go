//go:build !connectx9

// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"bytes"
	"encoding/binary"
	portqos "github.com/nvidia-dev/vmctl/devices/mlx5/shared/qos"
	"testing"
)

func TestSFReadsParentPauseWithoutManagementAuthority(t *testing.T) {
	parent, _ := sfManager(t)
	mustCommand(t, parent, 0x113, sfRequest(0x8000, 16))
	mustCommand(t, parent, 0x104, sfRequest(0x8000, 16))
	child := parent.sfs[0].model
	mustCommand(t, child, 0x104, make([]byte, 16))
	mustCommand(t, child, 0x102, make([]byte, 16))
	parent.portQoS.PauseTX = true
	parent.portQoS.PauseRX = true
	parent.portQoS.PFCTX = 8
	parent.portQoS.PFCRX = 16
	before := parent.portQoS

	// Linux mlx5_query_port_pause issues this 48-byte ACCESS_REG from SF netdevs.
	request := make([]byte, 48)
	binary.BigEndian.PutUint16(request[6:], 1)
	binary.BigEndian.PutUint16(request[10:], portqos.PFCC)
	request[17] = 1
	expected := firmware(t, parent, 0x805, request, len(request))
	if expected[0] != 0 || expected[24]&0x80 == 0 || expected[28]&0x80 == 0 {
		t.Fatalf("parent pause fixture: %x", expected)
	}
	if got := firmware(t, child, 0x805, request, len(request)); !bytes.Equal(got, expected) {
		t.Fatalf("SF pause read must reflect physical parent: got %x want %x", got, expected)
	}
	for _, name := range []string{"write", "uid", "other-register"} {
		t.Run(name, func(t *testing.T) {
			req := append([]byte(nil), request...)
			switch name {
			case "write":
				binary.BigEndian.PutUint16(req[6:], 0)
			case "uid":
				binary.BigEndian.PutUint16(req[2:], 1)
			case "other-register":
				req = req[:24]
				binary.BigEndian.PutUint16(req[10:], portqos.QPTS)
			}
			if got := firmware(t, child, 0x805, req, len(req)); got[0] != 3 {
				t.Fatalf("SF gained management authority: %x", got)
			}
			if parent.portQoS != before {
				t.Fatal("SF request changed physical port settings")
			}
		})
	}
}
