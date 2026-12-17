// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package main

import (
	"fmt"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/pcc"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/roce"
	"os"
)

func run() error {
	if len(os.Args) != 2 {
		return fmt.Errorf("usage: probe <output-file>")
	}
	packet, err := pcc.Request(roce.Packet{SourceMAC: [6]byte{2, 0, 0, 9, 129, 1}, DestinationMAC: [6]byte{2, 0, 0, 9, 129, 2}, SourceIP: [4]byte{198, 18, 81, 1}, DestinationIP: [4]byte{198, 18, 81, 2}}, dpa.PCCProbeID{Owner: 1, Process: 2, Sequence: 3})
	if err != nil {
		return err
	}
	frame, err := roce.Encode(packet)
	if err != nil {
		return err
	}
	return os.WriteFile(os.Args[1], frame, 0600)
}
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
