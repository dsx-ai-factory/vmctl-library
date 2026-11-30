// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package roce

import (
	"bytes"
	"fmt"
)

// CCMADResponse builds the bounded MAD envelope emitted by the public CX9
// DOCA NP response builder. request is the received MAD header (after UDP,
// BTH and DETH), not an Ethernet frame. Context bytes 8..31 are echoed opaque;
// their interpretation and response payload belong to the probe protocol.
// This does not generate timestamps, authorize a response, or transmit it.
func CCMADResponse(request []byte, payload [12]byte) ([]byte, error) {
	if len(request) < 36 {
		return nil, fmt.Errorf("truncated CCMAD request header")
	}
	response := make([]byte, 48)
	response[0], response[1], response[2], response[3] = 1, 0x0d, request[2], 0x81
	copy(response[8:32], request[8:32])
	copy(response[36:], payload[:])
	return response, nil
}

// MatchCCMADResponse checks the fixed response envelope constructed by the
// public NP implementation against its outstanding request. It returns an
// owned copy of the opaque application payload. Callers must separately check
// transport integrity, peer identity, request lifetime and duplicate replies;
// an echoed context is correlation data, not authentication.
// Extended/custom response formats are not accepted by this fixed-size path.
func MatchCCMADResponse(request, response []byte) ([12]byte, error) {
	var payload [12]byte
	if len(request) < 36 || len(response) != 48 {
		return payload, fmt.Errorf("invalid CCMAD envelope length")
	}
	if response[0] != 1 || response[1] != 0x0d || response[2] != request[2] || response[3] != 0x81 {
		return payload, fmt.Errorf("invalid CCMAD response type")
	}
	if !bytes.Equal(response[4:8], []byte{0, 0, 0, 0}) || !bytes.Equal(response[32:36], []byte{0, 0, 0, 0}) {
		return payload, fmt.Errorf("unsupported CCMAD response status or reserved fields")
	}
	if !bytes.Equal(response[8:32], request[8:32]) {
		return payload, fmt.Errorf("CCMAD response context mismatch")
	}
	copy(payload[:], response[36:48])
	return payload, nil
}

// MatchCCMADPacket adds the public NP response's UD transport and reversed
// endpoint checks. Both packets must first pass Decode's length/checksum/ICRC
// validation. NP replies use QP1/QKey 0x80010000 and preserve the UDP source
// port, rather than exchanging UDP ports like an ordinary datagram service.
// DSCP is deliberately not compared: the public NP API can change it.
func MatchCCMADPacket(request, response Packet) ([12]byte, error) {
	if request.Opcode != UDSendOnly || response.Opcode != UDSendOnly ||
		response.QPN != 1 || response.SourceQPN != 1 || response.QKey != 0x80010000 ||
		response.SourceMAC != request.DestinationMAC || response.DestinationMAC != request.SourceMAC ||
		response.SourceIP != request.DestinationIP || response.DestinationIP != request.SourceIP ||
		response.SourcePort != request.SourcePort {
		return [12]byte{}, fmt.Errorf("CCMAD response transport mismatch")
	}
	return MatchCCMADResponse(request.Payload, response.Payload)
}
