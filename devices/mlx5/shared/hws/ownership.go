// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package hws

// KernelFDBHandoff permits the kernel HWS equivalent of the verbs FLOW_TABLE_NUM
// destination. The driver validates the DevX handle before submitting UID zero.
// Callers resolve the target in their own function and retain its lifetime pins.
func KernelFDBHandoff(uid, targetOwner uint16, targetKind byte, targetVport uint16, embedded, manager, liveUser bool) bool {
	return uid == 0 && targetOwner != 0 && liveUser && embedded && manager && targetKind == 4 && targetVport == 0
}
