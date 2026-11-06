// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0
package model

import (
	"bytes"
	"github.com/nvidia-dev/vmctl/devices/mlx5/shared/hws"
)

// OFED fs.c steering_anchor_create_ft submits firmware tables with reserved
// shared UID. DevX ioctl handlers overwrite a user's supplied UID with its
// allocated context UID: shared UID is a trusted kernel command-channel identity,
// not another userspace context. Only its firmware tables gain shared visibility;
// user UIDs still cannot mutate them or use this identity for HWS objects/root.
func (m *Model) sharedAnchorOwner(uid uint16) bool {
	return uid == sharedSteeringUID && m.embedded && m.eswitchManager
}
func validSharedFlowCommand(op uint16, in []byte) bool {
	if op == 0x936 && in[24]&0x80 != 0 {
		clean := bytes.Clone(in)
		clean[24] &^= 0x80
		return validFirmwareFlowCommand(op, clean)
	}
	return validFirmwareFlowCommand(op, in)
}
func (m *Model) sharedAnchorTarget(uid uint16, table *flowTable) bool {
	return uid != sharedSteeringUID && (uid == 0 || m.userContexts[uid]) && table != nil && table.vport == 0 && m.sharedAnchorOwner(table.owner)
}
func (m *Model) sharedAnchorContinuation(from, to *flowTable, in, dest []byte) bool {
	return m.sharedAnchorOwner(from.owner) && to.owner == 0 && !to.rtc && from.kind == to.kind && from.vport == to.vport &&
		get(in, "set_fte_in", "ignore_flow_level") == 1 && validSharedFlowCommand(0x936, in) && allZero(dest[4:])
}

// kernelHWSFDBTarget is the UID-zero HWS root handoff into a live DevX table.
func (m *Model) kernelHWSFDBTarget(uid uint16, table *flowTable) bool {
	return table != nil && hws.KernelFDBHandoff(uid, table.owner, table.kind, table.vport, m.embedded, m.eswitchManager, m.userContexts[table.owner])
}
