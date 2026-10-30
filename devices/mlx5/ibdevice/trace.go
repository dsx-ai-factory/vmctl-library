// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package ibdevice

import (
	"log"

	"github.com/nvidia-dev/vmctl/devices/mlx5/model"
	"github.com/nvidia-dev/vmctl/internal/diagnostic"
)

// configureTrace writes opt-in firmware evidence through the process logger.
// It opens no host files and never records RDMA payload buffers. Packet/DMA
// errors remain owned by their existing boundary regardless of this setting.
func configureTrace(m *model.Model, port, level string) error {
	switch level {
	case "", "off":
		return nil
	case "error", "debug":
		m.Trace = func(opcode, modifier uint16, input []byte, outputSize int, status byte) {
			if level == "error" && status == 0 {
				return
			}
			log.Printf("mlx5-ib port=%s opcode=%#x modifier=%#x input_bytes=%d output_bytes=%d status=%#x request_prefix=%x",
				port, opcode, modifier, len(input), outputSize, status, input[:min(len(input), 320)])
		}
		return nil
	default:
		return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "Invalid InfiniBand device log level",
			Fields: []diagnostic.Field{{Label: "attachment port", Value: port}, {Label: "log level", Value: level}},
			Hint:   "set parameters.log_level to off, error, or debug"}
	}
}
