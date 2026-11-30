// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dma

import "github.com/NVIDIA/vmctl/devices/mlx5/shared/protocol"

// KeyBudget bounds the shared key namespace and translation backing. Free UMR
// cache entries have a separate ceiling so speculative kernel cache fills
// cannot consume every slot needed by physical, registered, or device keys.
// Admission and the subsequent insertion must be serialized by the adapter.
type KeyBudget struct {
	Total, Free      uint32
	TranslationBytes uint64
}

func (b KeyBudget) Next(keys Keys, free bool, pages uint64) (uint32, bool) {
	if b.Total == 0 || b.Total > 0xffffff || len(keys.Contexts) >= int(b.Total) || pages > b.TranslationBytes/8 {
		return 0, false
	}
	remaining := b.TranslationBytes/8 - pages
	for _, entries := range keys.Pages {
		if uint64(len(entries)) > remaining {
			return 0, false
		}
		remaining -= uint64(len(entries))
	}
	if free {
		var count uint32
		for _, ctx := range keys.Contexts {
			if protocol.Get(ctx, "mkc", "free") != 0 {
				count++
			}
		}
		if count >= b.Free {
			return 0, false
		}
	}
	for id := uint32(1); id <= b.Total; id++ {
		if keys.Contexts[id] == nil {
			return id, true
		}
	}
	return 0, false
}
