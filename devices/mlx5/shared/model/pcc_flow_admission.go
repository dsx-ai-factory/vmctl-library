// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

// bindRoutedFlow installs the pacer and event route as one operation. The
// caller serializes resource admission on the model event loop. A failure
// occurs before any event can reach a worker, so its unused tag can be released.
func (r *pccRateBinding) bindRoutedFlow(m *Model, configuration, cqn, qpn uint32, vhca uint16, port, plane byte) error {
	if err := r.bindFlow(m, qpn, m.portLineRateBPS()); err != nil {
		return err
	}
	if err := r.routeTX(m, configuration, cqn, qpn, vhca, port, plane); err != nil {
		q := r.flows[qpn]
		if q.pacer == r.pacers[qpn] {
			q.pacer = nil
		}
		// Unlike removePCCFlow, this tag has never been published. No worker
		// quiescence is necessary to reclaim this failed admission's slot.
		_ = r.tags.Release(r.flowTags[qpn])
		delete(r.flowTags, qpn)
		delete(r.flows, qpn)
		delete(r.pacers, qpn)
		return err
	}
	return nil
}
