// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: Apache-2.0

package model

import "github.com/nvidia-dev/vmctl/shared/mlx5/ethernet"

var validRSSSelectors = ethernet.ValidRSSSelectors
var packetMatch = ethernet.PacketMatch
var boundedIP = ethernet.BoundedIP
var vxlanInner = ethernet.VxlanInner
var validTransportHeader = ethernet.ValidTransportHeader
var outerIPSecSPI = ethernet.OuterIPSecSPI
var packetMatchOuter = ethernet.PacketMatchOuter
var rssHash = ethernet.RssHash
