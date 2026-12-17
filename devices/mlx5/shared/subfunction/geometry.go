// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package subfunction

import "fmt"

// Geometry describes caller-owned SF slots. LogSizeKiB is the MFT exponent
// in KiB; HCA log_min_sf_size expresses the same stride in 4-KiB pages.
type Geometry struct {
	Count      uint16
	LogSizeKiB uint8
}

func (g Geometry) Validate() error {
	if g.Count == 0 || g.Count > 63 || g.LogSizeKiB < 10 || g.LogSizeKiB > 14 {
		return fmt.Errorf("SF geometry requires 1 through 63 slots and a log2 KiB size from 10 through 14; got %d/%d", g.Count, g.LogSizeKiB)
	}
	return nil
}
func (g Geometry) Stride() uint64 { return uint64(1024) << g.LogSizeKiB }
func (g Geometry) Slot(offset uint64) (uint16, uint64, bool) {
	if g.Count == 0 || g.Count > 63 || g.LogSizeKiB < 10 || g.LogSizeKiB > 14 {
		return 0, 0, false
	}
	stride := g.Stride()
	if offset >= uint64(g.Count)*stride {
		return 0, 0, false
	}
	return uint16(offset / stride), offset % stride, true
}
