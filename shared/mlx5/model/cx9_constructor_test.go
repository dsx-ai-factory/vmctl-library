//go:build connectx9

package model

import "github.com/nvidia-dev/vmctl/pkg/device"

func newProfileModel(memory device.Memory) (*Model, error) { return NewConnectX9(memory) }
