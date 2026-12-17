// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestAllocatedSFGeneral2Observation(t *testing.T) {
	m, _ := sfManager(t)
	request := sfRequest(SFBaseID, 16)
	mustCommand(t, m, opAllocSF, request)
	query := sfRequest(SFBaseID, 16)
	query[8] = 0x80
	want := m.sfs[0].model.general2Caps()
	for _, mode := range []uint16{0, 1} {
		binary.BigEndian.PutUint16(query[6:], 0x40|mode)
		out := firmware(t, m, 0x100, query, 4112)
		if out[0] != 0 || !bytes.Equal(out[16:272], want[:]) {
			t.Fatalf("mode%d: %x", mode, out[:32])
		}
	}
	mustCommand(t, m, opDeallocSF, request)
	if out := firmware(t, m, 0x100, query, 4112); out[0] != 5 {
		t.Fatal("retired SF caps remained observable")
	}
}
