// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
// Package pcc connects the emulated adapters' probe transport and PCC runtime.
package pcc

import (
	"bytes"
	"encoding/binary"
	"fmt"

	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/roce"
)

// This is an explicitly versioned emulator-to-emulator correlation format in
// the public NP envelope's opaque echoed context. It is not a reconstruction
// of undocumented hardware CCMAD fields and must not be advertised as such.
// The two remote timestamps are measured by the peer, never synthesized here.
var wireMarker = [4]byte{'V', 'M', 'P', 1}

// Request builds a probe addressed like the supplied data-flow path. Only its
// network endpoints and traffic class are copied; RC sequencing is untouched.
func Request(path roce.Packet, id dpa.PCCProbeID) (roce.Packet, error) {
	if id.Owner == 0 || id.Process == 0 || id.Sequence == 0 {
		return roce.Packet{}, dpa.ErrRange
	}
	if path.DSCP > 63 || path.SourceMAC == ([6]byte{}) || path.DestinationMAC == ([6]byte{}) || path.SourceIP == ([4]byte{}) || path.DestinationIP == ([4]byte{}) {
		return roce.Packet{}, dpa.ErrRange
	}
	payload := make([]byte, 48)
	copy(payload, []byte{1, 0x21, 1, 1})
	copy(payload[8:12], wireMarker[:])
	binary.BigEndian.PutUint16(payload[12:14], id.Owner)
	binary.BigEndian.PutUint64(payload[16:24], uint64(id.Process))
	binary.BigEndian.PutUint64(payload[24:32], id.Sequence)
	port := path.SourcePort
	if port == 0 {
		port = 49152
	}
	return roce.Packet{Opcode: roce.UDSendOnly, QPN: 1, SourceQPN: 1, QKey: 0x80010000,
		SourceMAC: path.SourceMAC, DestinationMAC: path.DestinationMAC, SourceIP: path.SourceIP, DestinationIP: path.DestinationIP,
		DSCP: path.DSCP, SourcePort: port, Payload: payload}, nil
}

// Identity recognizes only this emulator format. It does not authorize a
// reply: the outstanding request, peer, and lifetime still must match.
func Identity(packet roce.Packet) (dpa.PCCProbeID, error) {
	p := packet.Payload
	if packet.Opcode != roce.UDSendOnly || len(p) != 48 || !bytes.Equal(p[8:12], wireMarker[:]) || p[14] != 0 || p[15] != 0 {
		return dpa.PCCProbeID{}, dpa.ErrPermission
	}
	id := dpa.PCCProbeID{Owner: binary.BigEndian.Uint16(p[12:14]), Process: dpa.Handle(binary.BigEndian.Uint64(p[16:24])), Sequence: binary.BigEndian.Uint64(p[24:32])}
	if id.Owner == 0 || id.Process == 0 || id.Sequence == 0 {
		return dpa.PCCProbeID{}, dpa.ErrPermission
	}
	return id, nil
}

// Response constructs the public NP response envelope for an admitted
// emulator request. received and sent come from the peer's real clock at RX
// and link admission. A rejected send must rebuild with a fresh sent value.
func Response(request roce.Packet, received, sent uint32, dscp byte) (roce.Packet, error) {
	if _, err := Identity(request); err != nil {
		return roce.Packet{}, err
	}
	p := request.Payload
	if request.QPN != 1 || request.SourceQPN != 1 || request.QKey != 0x80010000 || request.SourcePort == 0 || dscp > 63 ||
		!bytes.Equal(p[:8], []byte{1, 0x21, 1, 1, 0, 0, 0, 0}) || !bytes.Equal(p[32:], make([]byte, 16)) {
		return roce.Packet{}, dpa.ErrPermission
	}
	var data [12]byte
	binary.BigEndian.PutUint32(data[:4], received)
	binary.BigEndian.PutUint32(data[4:8], sent)
	binary.BigEndian.PutUint32(data[8:], 1) // Emulator payload version.
	payload, err := roce.CCMADResponse(p, data)
	if err != nil {
		return roce.Packet{}, err
	}
	return roce.Packet{Opcode: roce.UDSendOnly, QPN: 1, SourceQPN: 1, QKey: 0x80010000, Solicited: true, AckRequest: true,
		SourceMAC: request.DestinationMAC, DestinationMAC: request.SourceMAC, SourceIP: request.DestinationIP, DestinationIP: request.SourceIP,
		DSCP: dscp, SourcePort: request.SourcePort, Payload: payload}, nil
}

// Match validates the peer and complete echoed context before exposing remote
// measurements. Both arguments must have passed normal wire decoding.
func Match(request, response roce.Packet) (received, sent uint32, err error) {
	if _, err = Identity(request); err != nil {
		return 0, 0, err
	}
	data, err := roce.MatchCCMADPacket(request, response)
	if err != nil {
		return 0, 0, err
	}
	if binary.BigEndian.Uint32(data[8:]) != 1 {
		return 0, 0, fmt.Errorf("unsupported emulator probe payload version")
	}
	return binary.BigEndian.Uint32(data[:4]), binary.BigEndian.Uint32(data[4:8]), nil
}
