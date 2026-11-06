// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package hws

import (
	"github.com/nvidia-dev/vmctl/devices/mlx5/shared/ethernet"
	"github.com/nvidia-dev/vmctl/devices/mlx5/shared/protocol"
)

var boundedIP = ethernet.BoundedIP
var validTransportHeader = ethernet.ValidTransportHeader
var packetMatch = ethernet.PacketMatch
var checksum = ethernet.Checksum

func allZero(b []byte) bool {
	for _, v := range b {
		if v != 0 {
			return false
		}
	}
	return true
}

type wireField = protocol.Field

func field(layout, name string) wireField { return protocol.Lookup(layout, name) }

func field32(layout, name string) wireField { return protocol.Lookup32(layout, name) }

func get(b []byte, layout, name string) uint64 { return protocol.Get(b, layout, name) }

func get32(b []byte, layout, name string) uint32 { return protocol.Get32(b, layout, name) }

func getField(b []byte, f wireField) uint64 { return protocol.GetField(b, f) }

func get32Field(b []byte, f wireField) uint32 { return protocol.Get32Field(b, f) }

func set(b []byte, layout, name string, value uint64) { protocol.Set(b, layout, name, value) }

func setField(b []byte, f wireField, value uint64) { protocol.SetField(b, f, value) }

func section(b []byte, layout, name string) []byte { return protocol.Section(b, layout, name) }

func layoutSize(name string) int { return protocol.Size(name) }
