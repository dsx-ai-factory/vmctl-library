// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

// Package dma implements bounded guest-memory access without a device SDK dependency.
package dma

// Memory is synchronous. Implementations must not retain the borrowed buffer.
type Memory interface {
	Read(address uint64, data []byte) error
	Write(address uint64, data []byte) error
}
