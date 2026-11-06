// SPDX-License-Identifier: Apache-2.0
package model

import "github.com/nvidia-dev/vmctl/devices/mlx5/shared/dma"

func (m *Model) mkeyBudget() dma.KeyBudget {
	b := dma.KeyBudget{Total: 64, Free: 64, TranslationBytes: 64 << 20}
	if m.pccReactionPoint && m.sf == nil {
		b.Total, b.Free = 512, 256
	}
	return b
}
func (m *Model) nextMKey(free bool, pages uint64) (uint32, bool) {
	return m.mkeyBudget().Next(dma.Keys{Contexts: m.mkeys, Pages: m.mkeyPages}, free, pages)
}
