// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: Apache-2.0
package main

import (
	"encoding/hex"
	"github.com/nvidia-dev/vmctl/devices/mlx5/shared/vpd"
	"strings"
)

// The configured board MAC already defines this model's system GUID. Use that
// same board identity for every PF/plane, independent of function MAC fixups.
// These are explicitly software product/part identifiers, not vendor FRU claims.
func softwareVPD(boardMAC [6]byte) ([vpd.Size]byte, error) {
	return vpd.Encode(vpd.Identity{Product: "vmctl BlueField-4 software NIC", PartNumber: "VM-BF4-0001", SerialNumber: "VM" + strings.ToUpper(hex.EncodeToString(boardMAC[:]))})
}
