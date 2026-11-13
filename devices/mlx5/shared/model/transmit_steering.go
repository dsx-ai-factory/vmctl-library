// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0
package model

func (m *Model) steerTransmitWithRegisterA(frames [][]byte, registerA uint32) ([][]byte, []*flowEvaluation) {
	if m.txRoot == 0 {
		return frames, nil
	}
	kept := make([][]byte, 0, len(frames))
	evaluations := make([]*flowEvaluation, 0, len(frames))
	for _, frame := range frames {
		out, evaluation, keep, err := m.steerTransmitRegisters(frame, packetMatch(frame), registerA, 0, 0)
		if err != nil {
			m.tracePacketDrop(err)
			continue
		}
		if !keep {
			continue
		}
		kept = append(kept, out)
		evaluations = append(evaluations, evaluation)
	}
	return kept, evaluations
}

func (m *Model) steerTransmitRegisters(frame []byte, match [512]byte, registerA, registerB, flowTag uint32) ([]byte, *flowEvaluation, bool, error) {
	packet := &flowPacket{frame: frame, registerA: registerA, registerB: registerB, flowTag: flowTag}
	evaluation := &flowEvaluation{octets: uint64(len(frame))}
	if m.txRoot != 0 {
		effects := flowWalkEffects{evaluation: evaluation}
		hit, updated, end, err := m.walkPacketFlowResult(m.txRoot, match, &effects, packet)
		if err != nil {
			evaluation.commit()
			return nil, evaluation, false, err
		}
		match = updated
		if end != flowMiss && (end != flowHit || hit.action&1 == 0) {
			evaluation.commit()
			return nil, evaluation, false, nil
		}
	}
	copy(evaluation.metadata[:], match[208:240])
	evaluation.registerB, evaluation.flowTag = packet.registerB, packet.flowTag
	return packet.frame, evaluation, true, nil
}
