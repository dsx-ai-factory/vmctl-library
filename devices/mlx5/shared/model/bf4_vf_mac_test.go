//go:build !connectx9

// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/functioncontrol"
	"testing"
)

func vfMACRequest(number uint16, mac [6]byte) []byte {
	in := make([]byte, 512)
	in[8] = 0x80
	binary.BigEndian.PutUint16(in[10:], number)
	binary.BigEndian.PutUint32(in[12:], 8)
	copy(in[502:508], mac[:])
	return in
}
func TestVFDefaultMACBeforeFrontendAndDriverReload(t *testing.T) {
	manager, _ := bf4HWSManager(t)
	manager.hostVFMax = 46
	manager.hostFactoryMAC = [6]byte{2, 3, 4, 5, 6, 7}
	pf, mem := newTestModel(t)
	if err := pf.DeclareVFs(46); err != nil {
		t.Fatal(err)
	}
	manager.SetVFMACPublisher(pf.SetVFDefaultMAC)
	mac := [6]byte{2, 9, 8, 7, 6, 46}
	out := firmware(t, manager, 0x755, vfMACRequest(46, mac), 16)
	if out[0] != 0 {
		t.Fatalf("permanent MAC command rejected: %x", out)
	}
	query := make([]byte, 16)
	query[8] = 0x80
	binary.BigEndian.PutUint16(query[10:], 46)
	reply := firmware(t, manager, 0x754, query, 272)
	if reply[0] != 0 || [6]byte(reply[262:268]) != mac {
		t.Fatal("pre-creation readback differs")
	}
	if err := manager.SetRemoteVF(46, functioncontrol.VportSnapshot{}, false, nil); err != nil {
		t.Fatal(err)
	}
	reply = firmware(t, manager, 0x754, query, 272)
	if [6]byte(reply[262:268]) != mac {
		t.Fatal("absent observation erased desired address")
	}
	pf.enabled, pf.initialized = true, true
	pf.vfEnabled[45] = true
	vf, err := pf.NewVF(45, mem)
	if err != nil {
		t.Fatal(err)
	}
	if vf.port.mac != mac {
		t.Fatal("new VF default differs")
	}
	next := [6]byte{2, 11, 12, 13, 14, 15}
	if err := pf.SetVFDefaultMAC(46, next); err != nil {
		t.Fatal(err)
	}
	if vf.port.mac != mac {
		t.Fatal("pending address changed running frontend")
	}
	if out := firmware(t, vf, opEnableHCA, make([]byte, 16), 16); out[0] != 0 || vf.port.mac != next {
		t.Fatal("reload did not latch configured MAC", out, vf.port.mac)
	}
	if manager.hostFactoryMAC != [6]byte{2, 3, 4, 5, 6, 7} || manager.remoteVFNumber != 0 {
		t.Fatal("VF write changed PF")
	}
	for _, change := range []func([]byte){func(in []byte) { in[502] = 1 }, func(in []byte) { clear(in[502:508]) }, func(in []byte) { in[256] = 1 }, func(in []byte) { in[3] = 1 }, func(in []byte) { in[11] = 47 }} {
		bad := vfMACRequest(46, mac)
		change(bad)
		if out := firmware(t, manager, 0x755, bad, 16); out[0] == 0 {
			t.Fatal("invalid MAC write accepted")
		}
	}
	if pf.vfDefaultMAC[0] != [6]byte{} || pf.vfDefaultMAC[45] != next {
		t.Fatal("invalid writes changed slot defaults")
	}
}
