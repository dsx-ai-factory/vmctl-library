// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
	"os"
	"path/filepath"
	"testing"
)

func TestPublicDPALibrariesMailbox(t *testing.T) {
	root := os.Getenv("VMCTL_PUBLIC_PCC_FIXTURES")
	if root == "" {
		t.Skip("public SDK fixtures not supplied")
	}
	raw, err := os.ReadFile(filepath.Join(root, "spcx-device-7f588.elf"))
	if err != nil {
		t.Fatal(err)
	}
	lib, err := os.ReadFile(filepath.Join(root, "sdk/opt/mellanox/flexio/lib/cx9/libflexio-al-cp.so"))
	if err != nil {
		t.Fatal(err)
	}
	profile := new(Model)
	if err := profile.ConfigurePCCReactionPoint(true); err != dpa.ErrPermission {
		t.Fatal("PCC enabled without provisioned library", err)
	}
	if err := profile.ConfigureDPALibraries(map[string][]byte{"libflexio-al-cp.so": lib}); err != nil {
		t.Fatal(err)
	}
	if err := profile.ConfigurePCCReactionPoint(true); err != nil {
		t.Fatal(err)
	}
	caps := profile.general2Caps()
	if get(caps[:], "cmd_hca_cap_2", "general_obj_types_127_64") != 1<<(dpa.PCCConfigObject-64)|1<<(dpa.UARObject-64) || get(caps[:], "cmd_hca_cap_2", "max_pcc_cq_table_size") != 128 {
		t.Fatal("incorrect PCC RP capability profile")
	}
	if err := profile.ConfigureDPALibraries(nil); err != dpa.ErrPermission {
		t.Fatal("PCC library removed while advertised", err)
	}
	profile.initialized = true
	if err := profile.ConfigurePCCReactionPoint(false); err != dpa.ErrBusy {
		t.Fatal("live PCC capability changed", err)
	}
	profile.resetResources()
	if !profile.pccReactionPoint {
		t.Fatal("reset lost PCC attachment configuration")
	}
	m, mem, uid, hostUAR, sq, _, _, _ := counterASOFixture(t)
	pd := get32(m.objects[resourceKey{0x904, sq}].context[48:], "wq", "pd")
	pages := (len(raw) + 4095) / 4096
	u := steeringRequest(uid, 48+pages*8)
	binary.BigEndian.PutUint64(u[40:], uint64(pages))
	for n := 0; n < pages; n++ {
		binary.BigEndian.PutUint64(u[48+n*8:], uint64(0x60000+n*4096)|3)
	}
	mid := mustCommand(t, m, 0xa08, u)
	keyRequest := registeredKeyInput(uid, pd, mid)
	words := uint64((pages + 1) / 2)
	set(keyRequest[16:80], "mkc", "len", uint64(len(raw)))
	set(keyRequest[16:80], "mkc", "translations_octword_size", words)
	binary.BigEndian.PutUint32(keyRequest[96:], uint32(words))
	key := mustCommand(t, m, 0x200, keyRequest)<<8 | 0x77
	if err := mem.Write(0x60000, raw); err != nil {
		t.Fatal(err)
	}
	create := hwsRequest(uid, dpa.ProcessObject, 0, 272)
	binary.BigEndian.PutUint32(create[32:], key)
	binary.BigEndian.PutUint32(create[36:], uint32(len(raw)))
	binary.BigEndian.PutUint64(create[40:], 0x100000000)
	ownerStatus(t, m, dpa.CreateObject, create, 16, 3) // Missing DT_NEEDED library.
	if err := m.ConfigureDPALibraries(map[string][]byte{"libflexio-al-cp.so": lib}); err != nil {
		t.Fatal(err)
	}
	clear(lib) // Loader owns a snapshot, not the provisioning buffer.
	pid := mustCommand(t, m, dpa.CreateObject, create)
	got := make([]byte, 4)
	if err := m.dpaProcesses.Fetch(uid, m.dpaProcessIDs[pid], 0x40000000, got); err != nil || !bytes.Equal(got, []byte{0x23, 0x30, 0x35, 0}) {
		t.Fatal(err, got)
	}
	if err := m.dpaProcesses.Fetch(uid, m.dpaProcessIDs[pid], 0x48000000, got); err != nil {
		t.Fatal("library segment not mapped", err)
	}
	if err := m.ConfigureDPALibraries(nil); err != dpa.ErrBusy {
		t.Fatal("replaced live dependencies", err)
	}
	testPublicPCCEmptyWorker(t, m, mem, uid, pid, hostUAR, pd, raw)
	m.resetResources()
	if len(m.dpaLibraries) != 1 {
		t.Fatal("reset dropped attachment libraries")
	}
}
