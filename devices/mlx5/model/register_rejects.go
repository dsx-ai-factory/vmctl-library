// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package model

import "log"

// registerRejectKey groups rejected ACCESS_REG calls for rate limiting.
type registerRejectKey struct {
	reg, opMod uint16
	status     byte
}

// noteRejectedRegister reports an ACCESS_REG call the function answered with a
// failure, so a guest tool that gives up (mlxconfig exits 3 on BAD_OP) still
// leaves the register it needed in the device log. Each register, op_mod and
// status is reported on its 1st, 2nd, 4th, 8th... occurrence. The payload is
// never logged.
func (m *Model) noteRejectedRegister(reg, opMod uint16, payload int, status byte, handler string) {
	if m.registerRejects == nil {
		m.registerRejects = make(map[registerRejectKey]uint64)
	}
	key := registerRejectKey{reg, opMod, status}
	count := m.registerRejects[key] + 1
	m.registerRejects[key] = count
	if count&(count-1) != 0 {
		return
	}
	logf := m.RegisterRejectLog
	if logf == nil {
		logf = log.Printf
	}
	logf("warning: mlx5 ACCESS_REG rejected: attachment=%s register=0x%04x (%s) op_mod=%d (%s) payload=%dB status=%#x (%s) handler=%s count=%d",
		m.CaptureAttachment, reg, registerName(reg), opMod, accessMethod(opMod), payload, status, commandStatusName(status), handler, count)
}

// registerName names the registers mlx5 drivers and MFT commonly access, for
// log readability only; unknown IDs are still logged by number.
func registerName(reg uint16) string {
	switch reg {
	case 0x5002:
		return "PMLP"
	case 0x5003:
		return "PMTU"
	case 0x5004:
		return "PTYS"
	case 0x5006:
		return "PAOS"
	case 0x5008:
		return "PPCNT"
	case 0x5012:
		return "PMAOS"
	case 0x5023:
		return "PPLM"
	case 0x5031:
		return "PDDR"
	case 0x507f:
		return "PCAM"
	case 0x6001:
		return "NODE_DESC"
	case 0x7004:
		return "HOST_ENDIANNESS"
	case 0x9009:
		return "MTCAP"
	case 0x900a:
		return "MTMP"
	case 0x9014:
		return "MCIA"
	case 0x9020:
		return "MGIR"
	case 0x9024:
		return "MNVDA"
	case 0x9028:
		return "MFRL"
	case 0x9030:
		return "MNVQC"
	case 0x9033:
		return "MNVIA"
	case 0x9034:
		return "MNVGC"
	case 0x904a:
		return "MMHI"
	case 0x9050:
		return "MPEIN"
	case 0x9051:
		return "MPCNT"
	case 0x9053:
		return "MTPPS"
	case 0x9054:
		return "MTPPSE"
	case 0x9055:
		return "MTUTC"
	case 0x9056:
		return "MPEGC"
	case 0x9060:
		return "MCQS"
	case 0x9061:
		return "MCQI"
	case 0x9062:
		return "MCC"
	case 0x9063:
		return "MCDA"
	case 0x9064:
		return "MQIS"
	case 0x907f:
		return "MCAM"
	}
	return "unknown"
}

// accessMethod names an ACCESS_REG op_mod: 0 writes the register, 1 reads it.
func accessMethod(opMod uint16) string {
	switch opMod {
	case 0:
		return "write"
	case 1:
		return "query"
	}
	return "invalid"
}

func commandStatusName(status byte) string {
	switch status {
	case 0x1:
		return "internal error"
	case 0x2:
		return "bad operation"
	case 0x3:
		return "bad parameter"
	case 0x4:
		return "bad system state"
	case 0x5:
		return "bad resource"
	case 0x6:
		return "resource busy"
	case 0x50:
		return "bad input length"
	case 0x51:
		return "bad output length"
	}
	return "unknown"
}
