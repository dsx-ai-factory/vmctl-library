// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0
package model

import (
	"encoding/binary"

	"github.com/nvidia-dev/vmctl/shared/mlx5/dma"
)

// applyUMR updates a bounded MTT key only from the kernel's registration QP.
// Publish the context and translations together after validation and DMA.
func (m *Model) applyUMR(sq *nicObject, w []byte) (bool, error) {
	if !sq.registrationOnly {
		return false, nil
	}
	ctx, pages, ok, err := (dma.Keys{Contexts: m.mkeys, Pages: m.mkeyPages}).Update(w,
		func(pd uint32) bool { return m.resources[resourceKey{0x800, pd}] },
		func(key uint32, address uint64, data []byte) (bool, error) {
			return m.keyTransfer(key, get32(sq.context[48:], "wq", "pd"), address, data, false)
		})
	if !ok || err != nil {
		return false, err
	}
	id := binary.BigEndian.Uint32(w[12:16]) >> 8
	m.mkeys[id], m.mkeyPages[id] = ctx, pages
	return true, nil
}

// keyRange checks the entire span before any packet DMA, including page access.
func (m *Model) keyRange(key, pd uint32, address, length uint64, write bool) bool {
	return (dma.Keys{Contexts: m.mkeys, Pages: m.mkeyPages}).Range(key, pd, address, length, write)
}

func (m *Model) keyTransfer(key, pd uint32, address uint64, data []byte, write bool) (bool, error) {
	ok, err := (dma.Keys{Contexts: m.mkeys, Pages: m.mkeyPages}).Transfer(m.memory, key, pd, address, data, write)
	if err != nil {
		return false, dmaFailure("transfer registered memory", err)
	}
	return ok, nil
}
