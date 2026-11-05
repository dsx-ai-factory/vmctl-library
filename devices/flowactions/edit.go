// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

// Package flowactions executes the routing and rewrite actions used by DOCA
// Flow device emulation: MAC and IPv4 address SET, IPv4 TTL SET/ADD, and TCP/UDP
// port SET with checksum updates. Actions use logical fields; the caller owns
// rule matching, forwarding, counters, and device-specific command decoding.
package flowactions

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/nvidia-dev/vmctl/internal/diagnostic"
)

var (
	ErrInvalidPacket = errors.New("unsupported packet shape")
	ErrInvalidAction = errors.New("unsupported packet edit")
)

// Field identifies a logical header field, independent of firmware field IDs.
type Field uint8

const (
	SourceMACUpper Field = iota + 1 // Most significant 32 bits.
	SourceMACLower                  // Least significant 16 bits.
	DestinationMACUpper
	DestinationMACLower
	IPv4Source
	IPv4Destination
	IPv4TTL
	TCPSourcePort
	TCPDestinationPort
	UDPSourcePort
	UDPDestinationPort
	IPv4TotalLength // Read-only fields for copies into device-owned metadata.
	IPv4Protocol
	IPv4DSCP
	IPv4ECN
)

func (f Field) String() string {
	names := [...]string{"", "source MAC upper", "source MAC lower", "destination MAC upper", "destination MAC lower", "IPv4 source", "IPv4 destination", "IPv4 TTL", "TCP source port", "TCP destination port", "UDP source port", "UDP destination port", "IPv4 total length", "IPv4 protocol", "IPv4 DSCP", "IPv4 ECN"}
	if int(f) < len(names) && f != 0 {
		return names[f]
	}
	return fmt.Sprintf("field %d", f)
}

// Operation selects a replacement or a wrapping addition.
type Operation uint8

const (
	Set Operation = iota + 1
	Add           // Supported for the complete eight-bit IPv4 TTL field.
)

// Action addresses Length bits starting at Offset, counted from the least
// significant bit. Length must be explicit (1..32); Value is masked to it.
type Action struct {
	Operation Operation
	Field     Field
	Offset    uint8
	Length    uint8
	Value     uint32
}

// Apply executes a transaction. On failure it returns no packet; the caller's
// frame and actions are never modified. On success the caller owns the result.
func Apply(frame []byte, actions []Action) ([]byte, error) {
	editor := New(frame)
	for index, action := range actions {
		if _, err := editor.Edit(action); err != nil {
			return nil, &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "Cannot apply packet edit", Fields: []diagnostic.Field{{Label: "action index", Value: fmt.Sprint(index)}}, Cause: err}
		}
	}
	return editor.Bytes(), nil
}

// Editor owns a private packet copy. It lets a device interleave header edits
// with its own metadata operations. Publish Bytes only after all operations
// succeed; discard the editor after a failure. An editor is not concurrent-safe.
type Editor struct {
	frame []byte
}

func New(frame []byte) *Editor { return &Editor{frame: bytes.Clone(frame)} }

// Bytes transfers the working packet to the caller. Do not edit it concurrently
// with the editor or use the editor after publishing the packet.
func (e *Editor) Bytes() []byte { return e.frame }

type location struct {
	at, size, ip, checksum int
	width                  uint8
	shift                  uint8
}

func failure(cause error, field Field, condition, expected, actual string) error {
	return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "Packet edit is invalid", Fields: []diagnostic.Field{
		{Label: "field", Value: field.String()}, {Label: "condition", Value: condition},
		{Label: "expected", Value: expected}, {Label: "actual", Value: actual},
	}, Cause: cause}
}

func (e *Editor) locate(field Field) (location, error) {
	l := location{ip: -1, checksum: -1}
	if field < SourceMACUpper || field > IPv4ECN {
		return l, failure(ErrInvalidAction, field, "header field", "a supported logical field", fmt.Sprint(uint8(field)))
	}
	if len(e.frame) < 14 {
		return l, failure(ErrInvalidPacket, field, "Ethernet header length", "at least 14 bytes", fmt.Sprint(len(e.frame)))
	}
	switch field {
	case SourceMACUpper:
		l.at, l.size = 6, 4
	case SourceMACLower:
		l.at, l.size = 10, 2
	case DestinationMACUpper:
		l.at, l.size = 0, 4
	case DestinationMACLower:
		l.at, l.size = 4, 2
	}
	if l.size != 0 {
		l.width = uint8(l.size * 8)
		return l, nil
	}
	ip := 14
	ether := binary.BigEndian.Uint16(e.frame[12:14])
	if ether == 0x8100 || ether == 0x88a8 {
		if len(e.frame) < 18 {
			return l, failure(ErrInvalidPacket, field, "VLAN header length", "at least 18 bytes", fmt.Sprint(len(e.frame)))
		}
		ether, ip = binary.BigEndian.Uint16(e.frame[16:18]), 18
	}
	if ether != 0x800 {
		return l, failure(ErrInvalidPacket, field, "EtherType", "0x0800 (IPv4), with at most one VLAN tag", fmt.Sprintf("0x%04x", ether))
	}
	if len(e.frame) < ip+20 {
		return l, failure(ErrInvalidPacket, field, "IPv4 header length", "at least 20 bytes", fmt.Sprint(len(e.frame)-ip))
	}
	if e.frame[ip] != 0x45 {
		return l, failure(ErrInvalidPacket, field, "IPv4 version and header length", "0x45 (IPv4 without options)", fmt.Sprintf("0x%02x", e.frame[ip]))
	}
	fragment := binary.BigEndian.Uint16(e.frame[ip+6:])
	if fragment&0xbfff != 0 {
		return l, failure(ErrInvalidPacket, field, "IPv4 fragmentation", "unfragmented packet with only DF permitted", fmt.Sprintf("0x%04x", fragment))
	}
	total := int(binary.BigEndian.Uint16(e.frame[ip+2:]))
	if total < 20 || total > len(e.frame)-ip {
		return l, failure(ErrInvalidPacket, field, "IPv4 total length", fmt.Sprintf("20..%d bytes", len(e.frame)-ip), fmt.Sprint(total))
	}
	l.ip = ip
	if field == IPv4TTL {
		l.at, l.size, l.width = ip+8, 1, 8
		return l, nil
	}
	l4 := ip + 20
	protocol := e.frame[ip+9]
	switch protocol {
	case 17:
		if total < 28 {
			return l, failure(ErrInvalidPacket, field, "IPv4 UDP length", "at least 28 bytes", fmt.Sprint(total))
		}
		length := int(binary.BigEndian.Uint16(e.frame[l4+4:]))
		if length != total-20 {
			return l, failure(ErrInvalidPacket, field, "UDP length", fmt.Sprint(total-20), fmt.Sprint(length))
		}
		l.checksum = l4 + 6
	case 6:
		if total < 40 {
			return l, failure(ErrInvalidPacket, field, "IPv4 TCP length", "at least 40 bytes", fmt.Sprint(total))
		}
		length := int(e.frame[l4+12]>>4) * 4
		if length < 20 || length > total-20 {
			return l, failure(ErrInvalidPacket, field, "TCP header length", fmt.Sprintf("20..%d bytes", total-20), fmt.Sprint(length))
		}
		l.checksum = l4 + 16
	default:
		return l, failure(ErrInvalidPacket, field, "IPv4 transport protocol", "6 (TCP) or 17 (UDP)", fmt.Sprint(protocol))
	}
	switch field {
	case IPv4Source:
		l.at, l.size = ip+12, 4
	case IPv4Destination:
		l.at, l.size = ip+16, 4
	case TCPSourcePort, TCPDestinationPort, UDPSourcePort, UDPDestinationPort:
		want := byte(17)
		if field == TCPSourcePort || field == TCPDestinationPort {
			want = 6
		}
		if protocol != want {
			return l, failure(ErrInvalidPacket, field, "transport protocol for port edit", fmt.Sprint(want), fmt.Sprint(protocol))
		}
		l.at, l.size = l4, 2
		if field == TCPDestinationPort || field == UDPDestinationPort {
			l.at += 2
		}
	case IPv4TotalLength:
		l.at, l.size = ip+2, 2
	case IPv4Protocol:
		l.at, l.size = ip+9, 1
	case IPv4DSCP:
		l.at, l.size, l.width, l.shift = ip+1, 1, 6, 2
	case IPv4ECN:
		l.at, l.size, l.width = ip+1, 1, 2
	}
	if l.width == 0 {
		l.width = uint8(l.size * 8)
	}
	return l, nil
}

func (e *Editor) value(l location) uint32 {
	switch l.size {
	case 1:
		return uint32(e.frame[l.at]>>l.shift) & (0xffffffff >> (32 - l.width))
	case 2:
		return uint32(binary.BigEndian.Uint16(e.frame[l.at:]))
	default:
		return binary.BigEndian.Uint32(e.frame[l.at:])
	}
}

// Read returns a complete logical field from the current packet snapshot.
func (e *Editor) Read(field Field) (uint32, error) {
	l, err := e.locate(field)
	if err != nil {
		return 0, err
	}
	return e.value(l), nil
}

// Edit returns the complete updated field. Checksum deltas preserve the input
// checksum residual, including existing errors. A zero UDP checksum stays zero;
// a computed UDP zero is encoded as 0xffff. TTL addition wraps modulo 256 and
// does not implement a router's expired-TTL drop policy.
func (e *Editor) Edit(action Action) (uint32, error) {
	l, err := e.locate(action.Field)
	if err != nil {
		return 0, err
	}
	if action.Field >= IPv4TotalLength {
		return 0, failure(ErrInvalidAction, action.Field, "field access", "a writable field", "read-only field")
	}
	if action.Length == 0 || action.Length > l.width || uint16(action.Offset)+uint16(action.Length) > uint16(l.width) {
		return 0, failure(ErrInvalidAction, action.Field, "bit range", fmt.Sprintf("1..%d bits within the field", l.width), fmt.Sprintf("offset %d, length %d", action.Offset, action.Length))
	}
	if action.Operation != Set && !(action.Operation == Add && action.Field == IPv4TTL && action.Offset == 0 && action.Length == 8) {
		return 0, failure(ErrInvalidAction, action.Field, "operation", "SET or full-width IPv4 TTL ADD", fmt.Sprint(action.Operation))
	}
	mask := uint32(0xffffffff) >> (32 - action.Length)
	old := e.value(l)
	updated := old & ^(mask<<action.Offset) | (action.Value&mask)<<action.Offset
	if action.Operation == Add {
		updated = (old + action.Value) & mask
	}
	if action.Field == IPv4TTL {
		at := l.ip + 10
		binary.BigEndian.PutUint16(e.frame[at:], ChecksumDelta(binary.BigEndian.Uint16(e.frame[at:]), old<<8, updated<<8))
	} else if l.ip >= 0 {
		if action.Field == IPv4Source || action.Field == IPv4Destination {
			at := l.ip + 10
			binary.BigEndian.PutUint16(e.frame[at:], ChecksumDelta(binary.BigEndian.Uint16(e.frame[at:]), old, updated))
		}
		check := binary.BigEndian.Uint16(e.frame[l.checksum:])
		udp := e.frame[l.ip+9] == 17
		if !udp || check != 0 {
			check = ChecksumDelta(check, old, updated)
			if udp && check == 0 {
				check = 0xffff
			}
			binary.BigEndian.PutUint16(e.frame[l.checksum:], check)
		}
	}
	switch l.size {
	case 1:
		e.frame[l.at] = byte(updated)
	case 2:
		binary.BigEndian.PutUint16(e.frame[l.at:], uint16(updated))
	case 4:
		binary.BigEndian.PutUint32(e.frame[l.at:], updated)
	}
	return updated, nil
}

// ChecksumDelta applies RFC 1624 equation 3 to two changed 16-bit words.
func ChecksumDelta(checksum uint16, old, updated uint32) uint16 {
	sum := uint32(^checksum) + uint32(^uint16(old>>16)) + uint32(uint16(updated>>16)) + uint32(^uint16(old&0xffff)) + uint32(uint16(updated&0xffff))
	for sum>>16 != 0 {
		sum = (sum & 0xffff) + (sum >> 16)
	}
	return ^uint16(sum)
}
