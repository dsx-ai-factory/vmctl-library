// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package vpd_test

import (
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/vpd"
	"strings"
	"testing"
)

func TestStandardReadOnlyRecordsAndChecksum(t *testing.T) {
	id := vpd.Identity{Product: "vmctl software NIC", PartNumber: "VM-CX9-0001", SerialNumber: "VM024901000101"}
	data, err := vpd.Encode(id)
	if err != nil {
		t.Fatal(err)
	}
	if data[0] != 0x82 {
		t.Fatal("identifier tag")
	}
	n := int(binary.LittleEndian.Uint16(data[1:3]))
	if string(data[3:3+n]) != id.Product {
		t.Fatal("product identifier")
	}
	at := 3 + n
	if data[at] != 0x90 {
		t.Fatal("read-only tag")
	}
	size := int(binary.LittleEndian.Uint16(data[at+1 : at+3]))
	end := at + 3 + size
	values := map[string]string{}
	for at = at + 3; at < end; {
		key := string(data[at : at+2])
		n = int(data[at+2])
		at += 3
		if at+n > end {
			t.Fatal("keyword exceeds read-only resource")
		}
		values[key] = string(data[at : at+n])
		at += n
	}
	if values["PN"] != id.PartNumber || values["SN"] != id.SerialNumber || len(values["RV"]) != 1 || data[end] != 0x78 {
		t.Fatalf("incorrect records: %+v", values)
	}
	var sum byte
	for _, b := range data[:end] {
		sum += b
	}
	if sum != 0 {
		t.Fatal("invalid RV checksum")
	}
	for _, b := range data[end+1:] {
		if b != 0 {
			t.Fatal("nonzero padding")
		}
	}
}

func TestCapacityAndInvalidIdentity(t *testing.T) {
	id := vpd.Identity{Product: "P", PartNumber: "N", SerialNumber: strings.Repeat("S", 109)}
	data, err := vpd.Encode(id)
	if err != nil || data[127] != 0x78 {
		t.Fatalf("exact capacity: %v", err)
	}
	id.SerialNumber += "S"
	if _, err := vpd.Encode(id); err == nil {
		t.Fatal("oversize accepted")
	}
	for _, bad := range []vpd.Identity{{}, {Product: "P", PartNumber: "N"}, {Product: "P", PartNumber: "N", SerialNumber: "bad\nserial"}, {Product: "é", PartNumber: "N", SerialNumber: "S"}, {Product: strings.Repeat("P", 256), PartNumber: "N", SerialNumber: "S"}} {
		data, err := vpd.Encode(bad)
		if err == nil || data != [vpd.Size]byte{} {
			t.Fatal("invalid identity produced records")
		}
	}
}
