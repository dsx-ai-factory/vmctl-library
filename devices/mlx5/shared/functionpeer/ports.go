// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package functionpeer

import "strconv"

// Port names are part of each frontend's attachment contract.
func (e *Endpoint) peerPort(host bool, plane uint8) string {
	role := "dpu"
	suffix := "-b"
	if e.connectX9 {
		role, suffix = "ecpf", strconv.Itoa(int(plane))
	}
	if host {
		role = "host"
	}
	if plane != 0 {
		role += suffix
	}
	return role
}
