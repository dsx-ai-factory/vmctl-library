// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import "encoding/binary"

// PCCProbePriority is the update body written by the public CX9
// priv_doca_pcc_dev_probe_prio_set function. Transport control, queue ownership,
// producer ordering, and completion belong to the ASO executor, not this body.
type PCCProbePriority struct {
	QPN     uint32
	Enabled bool
	DSCP    byte
}

// DecodePCCProbePriority decodes one bounded 128-byte WQE body. Its caller
// must first identify the supported operation from the queue's control fields;
// this function alone does not distinguish it from other ASO commands.
func DecodePCCProbePriority(wqe []byte) (PCCProbePriority, error) {
	if len(wqe) != 128 {
		return PCCProbePriority{}, ErrRange
	}
	qpn := binary.BigEndian.Uint32(wqe[12:16])
	enable := binary.BigEndian.Uint32(wqe[20:24])
	dscp := binary.BigEndian.Uint32(wqe[88:92])
	if qpn == 0 || qpn > 0xffffff || enable > 1 || dscp > 63 || enable == 0 && dscp != 0 {
		return PCCProbePriority{}, ErrRange
	}
	return PCCProbePriority{QPN: qpn, Enabled: enable == 1, DSCP: byte(dscp)}, nil
}
