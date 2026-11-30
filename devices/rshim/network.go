// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package main

import (
	"github.com/NVIDIA/vmctl/internal/diagnostic"
	"github.com/NVIDIA/vmctl/pkg/device"
	"sync"
)

// The network belongs to the attachment, not to its restartable worker.
// Freeze/resume must retain even a nil (unbound) network result.
func attachmentNetwork(provider any, notifier device.Notifier) func() (device.PacketNetwork, error) {
	return sync.OnceValues(func() (device.PacketNetwork, error) {
		network, ok := provider.(device.NetworkProvider)
		if !ok {
			return nil, &diagnostic.Error{Code: diagnostic.CodeUnavailable, Summary: "RShim network services are unavailable"}
		}
		return network.Network(notifier)
	})
}
