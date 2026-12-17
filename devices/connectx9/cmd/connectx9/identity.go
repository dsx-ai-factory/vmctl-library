// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package main

import (
	"fmt"
	"net"
)

func functionPlane(port, planes string) (uint8, bool, error) {
	count := 1
	switch planes {
	case "", "1":
	case "2":
		count = 2
	case "4":
		count = 4
	default:
		return 0, false, fmt.Errorf("planes must be 1, 2 or 4")
	}
	for plane := 0; plane < count; plane++ {
		suffix := ""
		if plane != 0 {
			suffix = fmt.Sprint(plane)
		}
		if port == "host"+suffix {
			return uint8(plane), false, nil
		}
		if port == "ecpf"+suffix {
			return uint8(plane), true, nil
		}
	}
	return 0, false, fmt.Errorf("port %q is unavailable with planes=%q", port, planes)
}

// Keep the existing plane 0/1 identities. The next two planes use a different
// octet so their identities cannot alias the ECPF role bit in the last octet.
func planeMAC(mac [6]byte, plane uint8) [6]byte {
	mac[5] ^= (plane & 1) << 6
	mac[4] ^= (plane >> 1) << 7
	return mac
}

func validatePlaneMACs(host [6]byte, override string, planes string) error {
	count := 1
	if planes == "2" {
		count = 2
	}
	if planes == "4" {
		count = 4
	}
	manager, err := functionMAC(host, override, true)
	if err != nil {
		return err
	}
	seen := map[[6]byte]bool{}
	for plane := 0; plane < count; plane++ {
		for _, base := range [][6]byte{host, manager} {
			mac := planeMAC(base, uint8(plane))
			if seen[mac] || mac == [6]byte{} || mac[0]&1 != 0 {
				return fmt.Errorf("host and ECPF plane MAC addresses must be distinct, nonzero and unicast")
			}
			seen[mac] = true
		}
	}
	return nil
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
