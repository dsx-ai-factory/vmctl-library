// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package hws

import (
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/steering"
)

type MetadataAction struct {
	steering.MetadataAction
	FromHashResult, ToRegisterB bool
}

// ParseMetadataAction includes the observed HWS HASH_RESULT and register-B
// forms as well as ordinary C-register SET/COPY. HASH_RESULT means the current
// matcher's full hash, not RSS or a table bucket. No metadata is changed here.
func ParseMetadataAction(a []byte) (MetadataAction, bool) {
	if len(a) == 8 {
		switch binary.BigEndian.Uint64(a) {
		case 0x3081000000560000:
			return MetadataAction{MetadataAction: steering.MetadataAction{Destination: 216, Mask: 0xffffffff}, FromHashResult: true}, true
		case 0x3081000800520400:
			return MetadataAction{MetadataAction: steering.MetadataAction{Destination: 232, Mask: 0xff0, DestinationShift: 4}, FromHashResult: true}, true
		case 0x3052000000500000:
			return MetadataAction{MetadataAction: steering.MetadataAction{Source: 232}, ToRegisterB: true}, true
		}
	}
	action, valid := steering.ParseMetadataAction(a)
	return MetadataAction{MetadataAction: action}, valid
}
