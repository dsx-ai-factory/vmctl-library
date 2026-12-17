// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package main

import (
	"fmt"
	"net"
)

func functionPlane(port, planes string) (uint8, bool, error) {
	if planes != "" && planes != "1" && planes != "2" {
		return 0, false, fmt.Errorf("planes must be 1 or 2")
	}
	switch port {
	case "host", "dpu":
		return 0, port == "dpu", nil
	case "host-b", "dpu-b":
		if planes == "2" {
			return 1, port == "dpu-b", nil
		}
	}
	return 0, false, fmt.Errorf("port %q is unavailable with planes=%q", port, planes)
}

// Each Ethernet endpoint needs its own identity, including the ECPF uplink.
// The system GUID still comes from the configured host MAC in setup.
func functionMAC(host [6]byte, override string, manager bool) ([6]byte, error) {
	ecpf := host
	ecpf[0] = ecpf[0]&0xfe | 2
	ecpf[5] ^= 0x80
	if override != "" {
		parsed, err := net.ParseMAC(override)
		if err != nil || len(parsed) != 6 {
			return [6]byte{}, fmt.Errorf("ecpf_mac must be a six-byte MAC")
		}
		copy(ecpf[:], parsed)
	}
	if ecpf == host || ecpf == [6]byte{} || ecpf[0]&1 != 0 {
		return [6]byte{}, fmt.Errorf("ecpf_mac must be unicast, nonzero and distinct from mac")
	}
	if manager {
		return ecpf, nil
	}
	return host, nil
}
