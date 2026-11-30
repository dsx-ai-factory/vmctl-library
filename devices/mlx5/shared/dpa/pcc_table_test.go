// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import (
	"encoding/binary"
	"testing"
)

func TestPCCFlowHintOwnershipAndRetirement(t *testing.T) {
	p, err := NewProcesses(1, 4, 1<<20, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	id, err := p.Create(7)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Reset()
	if err := p.ProvisionPCCTableForApplication(7, id, 2, 2); err != nil {
		t.Fatal(err)
	}
	address := pccTableBase | uint64(2)<<38 | 1<<35
	address += 0x2001 * 8
	for _, bad := range []struct {
		tag, qpn uint32
		dscp     byte
	}{{1, 23, 10}, {0x2000, 23, 10}, {0x2003, 23, 10}, {0x4001, 23, 10}, {0x2001, 0, 10}, {0x2001, 1 << 24, 10}, {0x2001, 23, 64}} {
		if err := p.SetPCCFlowHint(7, id, bad.tag, bad.qpn, bad.dscp); err != ErrRange {
			t.Fatal(bad, err)
		}
	}
	if err := p.SetPCCFlowHint(8, id, 0x2001, 23, 10); err != ErrPermission {
		t.Fatal(err)
	}
	var actual [8]byte
	for dscp := byte(0); dscp < 64; dscp++ {
		if err := p.SetPCCFlowHint(7, id, 0x2001, 23, dscp); err != nil {
			t.Fatal(err)
		}
		if err := p.Read(7, id, address, actual[:]); err != nil {
			t.Fatal(err)
		}
		if binary.LittleEndian.Uint32(actual[:4]) != 1<<31|uint32(dscp)<<25|15<<16 || binary.LittleEndian.Uint32(actual[4:]) != 23 {
			t.Fatal("public hint layout", actual)
		}
	}
	if err := p.Write(7, id, address, make([]byte, 8)); err != ErrPermission {
		t.Fatal("guest rewrote hint", err)
	}
	if err := p.SetPCCFlowHint(7, id, 0x2001, 24, 10); err != ErrBusy {
		t.Fatal("live tag redirected", err)
	}
	if err := p.ClearPCCFlowHint(8, id, 0x2001); err != ErrPermission {
		t.Fatal(err)
	}
	if err := p.ClearPCCFlowHint(7, id, 0x2001); err != nil {
		t.Fatal(err)
	}
	if err := p.Read(7, id, address, actual[:]); err != nil || actual != ([8]byte{}) {
		t.Fatal("hint not revoked", actual, err)
	}
	if err := p.SetPCCFlowHint(7, id, 0x2001, 23, 10); err != ErrBusy {
		t.Fatal("retired generation reused", err)
	}
	if err := p.SetPCCFlowHint(7, id, 0x2002, 24, 10); err != nil {
		t.Fatal(err)
	}
	if err := p.ReleasePCCTable(7, id); err != nil {
		t.Fatal(err)
	}
	if err := p.SetPCCFlowHint(7, id, 0x2002, 24, 10); err != ErrPermission {
		t.Fatal("released table updated", err)
	}
}

func TestPCCTableOwnershipAndRollback(t *testing.T) {
	p, err := NewProcesses(2, 4, 1<<20, 2<<20)
	if err != nil {
		t.Fatal(err)
	}
	id, err := p.Create(7)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.ProvisionPCCTable(8, id, 256); err != ErrPermission {
		t.Fatal(err)
	}
	// Conflict on the second mapping must roll back only the new first mapping.
	if err := p.Map(7, id, pccHintBase, 4096, Readable, nil); err != nil {
		t.Fatal(err)
	}
	if err := p.ProvisionPCCTable(7, id, 256); err != ErrRange {
		t.Fatal(err)
	}
	var data [8]byte
	if err := p.Read(7, id, pccTableBase, data[:]); err != ErrRange {
		t.Fatal("partial table retained", err)
	}
	if err := p.Read(7, id, pccHintBase, data[:]); err != nil {
		t.Fatal("existing mapping lost", err)
	}
	if err := p.Unmap(7, id, pccHintBase); err != nil {
		t.Fatal(err)
	}
	if err := p.ProvisionPCCTable(7, id, 256); err != nil {
		t.Fatal(err)
	}
	if err := p.ProvisionPCCTable(7, id, 256); err != ErrBusy {
		t.Fatal(err)
	}
	if err := p.Unmap(7, id, pccTableBase); err != ErrBusy {
		t.Fatal(err)
	}
	if err := p.Write(7, id, pccTableBase+256*128, data[:]); err != nil {
		t.Fatal(err)
	}
	if err := p.Write(7, id, pccHintBase+0x2001*8, data[:]); err != ErrPermission {
		t.Fatal(err)
	}
	if err := p.Fetch(7, id, pccTableBase, data[:]); err != ErrPermission {
		t.Fatal(err)
	}
	if err := p.ReleasePCCTable(8, id); err != ErrPermission {
		t.Fatal(err)
	}
	if err := p.ReleasePCCTable(7, id); err != nil {
		t.Fatal(err)
	}
	if err := p.Read(7, id, pccTableBase, data[:]); err != ErrRange {
		t.Fatal(err)
	}
	if err := p.ProvisionPCCTable(7, id, 256); err != nil {
		t.Fatal("budget not recovered", err)
	}
	p.Reset()
	if err := p.Read(7, id, pccHintBase, data[:]); err != ErrPermission {
		t.Fatal(err)
	}
}

func TestPCCApplicationTableAddressing(t *testing.T) {
	p, err := NewProcesses(1, 4, 1<<20, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	id, err := p.Create(7)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Reset()
	for _, application := range []uint16{1, 2, 65535} {
		base := pccTableBase | uint64(application)<<38
		hint := base | 1<<35
		if err := p.ProvisionPCCTableForApplication(7, id, application, 256); err != nil {
			t.Fatal(err)
		}
		var value [8]byte
		value[0] = byte(application)
		if err := p.Write(7, id, base+128, value[:]); err != nil {
			t.Fatal(err)
		}
		if err := p.Read(7, id, pccTableBase, value[:]); err != ErrRange {
			t.Fatal("unexpected application-zero alias", err)
		}
		for _, address := range []uint64{base, hint} {
			if err := p.Unmap(7, id, address); err != ErrBusy {
				t.Fatal("application mapping not pinned", err)
			}
		}
		if err := p.Write(7, id, hint, value[:]); err != ErrPermission {
			t.Fatal("hint table writable", err)
		}
		if err := p.ProvisionPCCTableForApplication(7, id, application+1, 256); err != ErrBusy {
			t.Fatal("second application admitted", err)
		}
		if err := p.ReleasePCCTable(7, id); err != nil {
			t.Fatal(err)
		}
		if err := p.Read(7, id, base, value[:]); err != ErrRange {
			t.Fatal("application table leaked", err)
		}
		if err := p.Read(7, id, hint, value[:]); err != ErrRange {
			t.Fatal("application hints leaked", err)
		}
	}
}
