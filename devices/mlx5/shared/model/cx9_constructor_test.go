// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

//go:build connectx9

package model

import "github.com/NVIDIA/vmctl/pkg/device"

func newProfileModel(memory device.Memory) (*Model, error) { return NewConnectX9(memory) }
