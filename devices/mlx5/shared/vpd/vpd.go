// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

// Package vpd encodes bounded read-only PCI Vital Product Data records.
// Devices own identity selection and lifetime; this package owns no resources.
package vpd

import "fmt"

const Size = 128

type Identity struct {
	Product, PartNumber, SerialNumber string
}

// Encode uses the standard identifier, VPD-R PN/SN/RV keywords and end tag.
// RV checksums all preceding bytes through its value. Zero padding is outside
// the encoded record length, as in the existing BF3 VPD presentation.
func Encode(id Identity) ([Size]byte, error) {
	var result [Size]byte
	for _, field := range []struct{ name, value string }{{"product", id.Product}, {"part number", id.PartNumber}, {"serial number", id.SerialNumber}} {
		if len(field.value) == 0 || len(field.value) > 255 {
			return result, fmt.Errorf("PCI VPD %s requires 1 to 255 printable ASCII bytes", field.name)
		}
		for _, c := range []byte(field.value) {
			if c < 0x20 || c > 0x7e {
				return result, fmt.Errorf("PCI VPD %s contains a non-printable ASCII byte", field.name)
			}
		}
	}
	records := 3 + len(id.PartNumber) + 3 + len(id.SerialNumber) + 4
	total := 3 + len(id.Product) + 3 + records + 1
	if total > Size {
		return result, fmt.Errorf("PCI VPD records require %d bytes, capacity is %d", total, Size)
	}
	data := []byte{0x82, byte(len(id.Product)), 0}
	data = append(data, id.Product...)
	data = append(data, 0x90, byte(records), 0, 'P', 'N', byte(len(id.PartNumber)))
	data = append(data, id.PartNumber...)
	data = append(data, 'S', 'N', byte(len(id.SerialNumber)))
	data = append(data, id.SerialNumber...)
	data = append(data, 'R', 'V', 1)
	var checksum byte
	for _, b := range data {
		checksum -= b
	}
	data = append(data, checksum, 0x78)
	copy(result[:], data)
	return result, nil
}
