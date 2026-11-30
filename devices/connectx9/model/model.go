// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
// Package model selects the device profile of the shared mlx5 model.
package model

import (
	shared "github.com/NVIDIA/vmctl/devices/mlx5/shared/model"
	"github.com/NVIDIA/vmctl/pkg/device"
)

type Model = shared.Model
type PacketLink = shared.PacketLink
type SFInitSegment = shared.SFInitSegment

const BARSize = shared.BARSize
const MSIXVectors = shared.MSIXVectors
const MaxSFs = shared.MaxSFs
const SFBaseID = shared.SFBaseID
const SFBARSize = shared.ConnectX9SFBARSize

func New(memory device.Memory) (*Model, error) { return shared.NewConnectX9(memory) }
