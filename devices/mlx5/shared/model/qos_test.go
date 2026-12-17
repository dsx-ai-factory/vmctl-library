// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	portqos "github.com/NVIDIA/vmctl/devices/mlx5/shared/qos"
	"testing"
)

func TestPhysicalPortQoSKernelAndManagement(t *testing.T) {
	m, _ := newTestModel(t)
	m.enabled, m.initialized, m.embedded, m.eswitchManager = true, true, true, true
	caps := m.maximumCaps()
	for _, name := range []string{"pcam_reg", "qcam_reg", "ets"} {
		if get(caps[:], "cmd_hca_cap", name) != 1 {
			t.Fatalf("missing %s", name)
		}
	}
	in := make([]byte, 16+portqos.RegisterSize(portqos.PCAM))
	binary.BigEndian.PutUint16(in[6:], 1)
	binary.BigEndian.PutUint16(in[10:], portqos.PCAM)
	if out := firmware(t, m, 0x805, in, len(in)); out[0] != 0 || out[16+22]&0x18 != 0x18 {
		t.Fatalf("missing PCAM buffer registers: %x", out)
	}
	// MFT and the kernel operate on the same port configuration.
	payload := make([]byte, 8)
	payload[1] = 1
	payload[7] = 2
	if m.AccessManagementRegister(portqos.QPTS, true, payload) != 0 {
		t.Fatal("MFT trust write")
	}
	in = make([]byte, 24)
	binary.BigEndian.PutUint16(in[6:], 1)
	binary.BigEndian.PutUint16(in[10:], portqos.QPTS)
	in[17] = 1
	if out := firmware(t, m, 0x805, in, len(in)); out[0] != 0 || out[23] != 2 {
		t.Fatalf("kernel readback: %x", out)
	}
	m.resetResources()
	m.enabled = true
	if m.portQoS.Trust != 2 {
		t.Fatal("HCA resource reload lost physical port state")
	}
	for _, kind := range []string{"uid", "host", "vf", "sf"} {
		t.Run(kind, func(t *testing.T) {
			other, _ := newTestModel(t)
			other.enabled, other.embedded, other.eswitchManager = true, true, true
			req := append([]byte(nil), in...)
			switch kind {
			case "uid":
				binary.BigEndian.PutUint16(req[2:], 1)
			case "host":
				other.embedded = false
			case "vf":
				other.parent = m
			case "sf":
				other.sf = &subfunction{}
			}
			if out := firmware(t, other, 0x805, req, len(req)); out[0] != 3 {
				t.Fatalf("unauthorized QoS accepted: %x", out)
			}
		})
	}
	m.Reset()
	if m.portQoS != portqos.NewPort() {
		t.Fatal("physical reset did not restore factory state")
	}
}

// Exact vendor MODIFY_CONG_PARAMS envelope captured from cnp_dscp sysfs.
func TestCapturedVendorCNPDSCP(t *testing.T) {
	m, _ := newTestModel(t)
	m.enabled, m.initialized, m.embedded, m.eswitchManager = true, true, true, true
	in := make([]byte, 288)
	in[11] = 2
	in[15] = 8
	in[58] = 48
	if out := firmware(t, m, 0x825, in, 16); out[0] != 0 {
		t.Fatalf("vendor CNP DSCP write rejected: %x", out)
	}
	query := make([]byte, 16)
	query[11] = 2
	if out := firmware(t, m, 0x824, query, 272); out[0] != 0 || out[42] != 48 {
		t.Fatalf("CNP DSCP readback: %x", out)
	}
	bad := append([]byte(nil), in...)
	bad[15] = 16
	bad[58] = 22
	if out := firmware(t, m, 0x825, bad, 16); out[0] == 0 {
		t.Fatal("unsupported congestion fields accepted")
	}
	if out := firmware(t, m, 0x824, query, 272); out[42] != 48 {
		t.Fatal("rejected write changed DSCP")
	}
}
