// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package functionpeer

import (
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/statistics"
	"github.com/NVIDIA/vmctl/pkg/device"
	"strconv"
)

// SetStatistics binds optional counters before attachment; packet paths allocate
// nothing for observations. Each PF/VF channel retains its own queue accounting.
func (e *Endpoint) SetStatistics(c *statistics.Collection) {
	e.statistics = c
	e.stats = c.Group("peer/pf")
	e.stats.Capacity(packetDepth)
	for _, f := range e.functions {
		if f != nil {
			f.setStatistics()
		}
	}
}
func (f *Function) setStatistics() {
	f.stats = f.endpoint.statistics.Group("peer/vf/" + strconv.Itoa(int(f.number)))
	f.stats.Capacity(packetDepth)
}
func observeSend(c *statistics.Counters, result device.SendResult) {
	c.Blocked(result == device.SendFull)
	switch result {
	case device.SendQueued:
		c.Add(statistics.TXPackets, 1)
	case device.SendFull:
		c.Add(statistics.QueueFullRejections, 1)
	case device.SendDisconnected:
		c.Add(statistics.TXDisconnectedWaits, 1)
	case device.SendInvalid:
		c.Add(statistics.TXInvalidRejections, 1)
	}
}
