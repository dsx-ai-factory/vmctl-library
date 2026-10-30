// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package management

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
)

// ProtocolError retains a rejected SMP's standard wire status and diagnostic.
// When HandleMAD returns both a reply and this error, the boundary should log
// the diagnostic once and deliver the reply, not terminate the whole device.
type ProtocolError struct {
	Status uint16
	Cause  error
}

func (e *ProtocolError) Error() string { return e.Cause.Error() }
func (e *ProtocolError) Unwrap() error { return e.Cause }

// HandleMAD services one complete SMP delivered to this SMA. The caller handles
// directed-route traversal and supplies only requests for this endpoint. The
// return/initial paths and hop pointer are preserved for the caller's return
// traversal. No input buffer is retained or modified.
//
// Bad framing, other management classes, or response packets yield no reply.
// Attribute/method/version rejection yields a wire reply and a ProtocolError.
func (p *Port) HandleMAD(request []byte) ([]byte, error) {
	if len(request) != MADSize {
		return nil, invalid("Invalid InfiniBand management datagram size", "actual bytes", fmt.Sprint(len(request)), "expected bytes", fmt.Sprint(MADSize))
	}
	if request[1] != ClassLIDRouted && request[1] != ClassDirectedRoute {
		return nil, invalid("Management datagram is not a subnet-management request", "management class", fmt.Sprintf("%#x", request[1]))
	}
	if request[3]&0x80 != 0 || binary.BigEndian.Uint16(request[4:6])&DirectionResponse != 0 {
		return nil, invalid("InfiniBand SMA received a response instead of a request", "method", fmt.Sprintf("%#x", request[3]), "status", fmt.Sprintf("%#x", binary.BigEndian.Uint16(request[4:6])))
	}
	reply := bytes.Clone(request)
	reply[3] = MethodGetResponse
	clear(reply[64:128])
	status := uint16(0)
	if request[1] == ClassDirectedRoute {
		status = DirectionResponse
	}
	var err error
	switch {
	case request[0] != 1 || request[2] != 1:
		err = p.reject(request, StatusBadVersion, "Unsupported InfiniBand management version", "base version", fmt.Sprint(request[0]), "class version", fmt.Sprint(request[2]))
	case request[3] != MethodGet && request[3] != MethodSet:
		err = p.reject(request, StatusUnsupportedMethod, "Unsupported InfiniBand management method")
	case binary.BigEndian.Uint16(request[4:6]) != 0 || binary.BigEndian.Uint16(request[18:20]) != 0:
		err = p.reject(request, StatusInvalidField, "Invalid InfiniBand management request header")
	case request[1] == ClassDirectedRoute && (request[7] >= 64 || request[6] > request[7]+1):
		err = p.reject(request, StatusInvalidField, "Invalid InfiniBand directed-route hop count", "hop pointer", fmt.Sprint(request[6]), "hop count", fmt.Sprint(request[7]))
	case binary.BigEndian.Uint64(request[24:32]) != 0:
		err = p.reject(request, StatusInvalidField, "Nonzero InfiniBand M_Key is unsupported")
	default:
		err = p.attribute(request, reply[64:128])
	}
	if err != nil {
		var protocol *ProtocolError
		if !errors.As(err, &protocol) {
			return nil, err
		}
		status |= protocol.Status
	}
	binary.BigEndian.PutUint16(reply[4:6], status)
	return reply, err
}

func (p *Port) reject(request []byte, status uint16, summary string, fields ...string) error {
	context := []string{
		"port GUID", fmt.Sprintf("%016x", p.state.PortGUID),
		"method", fmt.Sprintf("%#x", request[3]),
		"attribute", fmt.Sprintf("%#x", binary.BigEndian.Uint16(request[16:18])),
		"attribute modifier", fmt.Sprintf("%#x", binary.BigEndian.Uint32(request[20:24])),
	}
	context = append(context, fields...)
	return &ProtocolError{Status: status, Cause: invalid(summary, context...)}
}

func (p *Port) attribute(request, data []byte) error {
	attribute := binary.BigEndian.Uint16(request[16:18])
	modifier := binary.BigEndian.Uint32(request[20:24])
	set := request[3] == MethodSet
	switch attribute {
	case AttrNodeDescription:
		if modifier != 0 {
			return p.reject(request, StatusInvalidField, "NodeDescription requires attribute modifier zero")
		}
		if set {
			return p.reject(request, StatusUnsupportedAttr, "NodeDescription is read-only in this profile")
		}
		copy(data, p.state.Description[:])
	case AttrNodeInfo:
		if modifier != 0 {
			return p.reject(request, StatusInvalidField, "NodeInfo requires attribute modifier zero")
		}
		if set {
			return p.reject(request, StatusUnsupportedAttr, "NodeInfo is read-only")
		}
		info := p.NodeInfo()
		copy(data, info[:])
	case AttrPortInfo:
		if modifier > 1 {
			return p.reject(request, StatusInvalidField, "PortInfo selects an unavailable port", "supported port", "1")
		}
		if set {
			if err := p.setPortInfo(request); err != nil {
				return err
			}
		}
		info := p.PortInfo()
		copy(data, info[:])
	case AttrGUIDInfo:
		if modifier != 0 {
			return p.reject(request, StatusInvalidField, "GUIDInfo block is out of range", "supported block", "0")
		}
		if set {
			var guids [GIDCapacity]uint64
			for i := range guids {
				guids[i] = binary.BigEndian.Uint64(request[64+i*8:])
			}
			if guids[0] != p.state.PortGUID {
				return p.reject(request, StatusInvalidField, "GUIDInfo cannot replace the port's base GUID")
			}
			for i, guid := range guids {
				if guid != 0 {
					for j := 0; j < i; j++ {
						if guid == guids[j] {
							return p.reject(request, StatusInvalidField, "GUIDInfo contains duplicate GUIDs", "index", fmt.Sprint(i), "duplicate index", fmt.Sprint(j))
						}
					}
				}
			}
			p.state.GUIDs = guids
		}
		for i, guid := range p.state.GUIDs {
			binary.BigEndian.PutUint64(data[i*8:], guid)
		}
	case AttrPKeyTable:
		if modifier >= PKeyCapacity/32 {
			return p.reject(request, StatusInvalidField, "P_Key table block is out of range", "blocks", fmt.Sprint(PKeyCapacity/32))
		}
		base := int(modifier) * 32
		if set {
			for i := range 32 {
				p.state.PKeys[base+i] = binary.BigEndian.Uint16(request[64+i*2:])
			}
		}
		for i := range 32 {
			binary.BigEndian.PutUint16(data[i*2:], p.state.PKeys[base+i])
		}
	case AttrSMInfo:
		if modifier != 0 {
			return p.reject(request, StatusInvalidField, "SMInfo requires attribute modifier zero")
		}
		if set || p.sm == nil || !p.state.SMEnabled {
			return p.reject(request, StatusUnsupportedAttr, "SMInfo requires handling by the registered subnet manager")
		}
		binary.BigEndian.PutUint64(data[:8], p.sm.GUID)
		binary.BigEndian.PutUint64(data[8:16], p.sm.Key)
		binary.BigEndian.PutUint32(data[16:20], p.sm.Activity)
		data[20] = p.sm.Priority<<4 | p.sm.State
	default:
		return p.reject(request, StatusUnsupportedAttr, "Unsupported InfiniBand management attribute")
	}
	return nil
}

// NodeInfo is the 64-byte attribute payload, including its zero reserved tail.
func (p *Port) NodeInfo() [64]byte {
	var data [64]byte
	data[0], data[1], data[2], data[3] = 1, 1, 1, 1 // v1, CA, one port
	binary.BigEndian.PutUint64(data[4:12], p.state.SystemGUID)
	binary.BigEndian.PutUint64(data[12:20], p.state.NodeGUID)
	binary.BigEndian.PutUint64(data[20:28], p.state.PortGUID)
	binary.BigEndian.PutUint16(data[28:30], PKeyCapacity)
	binary.BigEndian.PutUint16(data[30:32], p.identity.DeviceID)
	binary.BigEndian.PutUint32(data[32:36], p.identity.Revision)
	data[36] = 1
	data[37], data[38], data[39] = byte(p.identity.VendorID>>16), byte(p.identity.VendorID>>8), byte(p.identity.VendorID)
	return data
}

// PortInfo reports a conservative 1X SDR link, one data VL and a 4096-byte MTU
// capability. These are functional wire parameters, not throughput claims.
func (p *Port) PortInfo() [64]byte {
	var data [64]byte
	binary.BigEndian.PutUint64(data[8:16], p.state.SubnetPrefix)
	binary.BigEndian.PutUint16(data[16:18], p.state.LID)
	binary.BigEndian.PutUint16(data[18:20], p.state.SMLID)
	capabilities := capSystemGUID
	if p.state.SMEnabled {
		capabilities |= capSM
	}
	binary.BigEndian.PutUint32(data[20:24], capabilities)
	data[28], data[29], data[30] = 1, 1, 1
	if p.state.PhysicalState == PhysicalLinkUp {
		data[31] = 1
		data[35] = 0x11 // active/enabled SDR
	} else {
		data[35] = 1 // SDR enabled, no active speed
	}
	data[32] = 0x10 | p.state.State
	data[33] = p.state.PhysicalState<<4 | p.linkDownDefault
	data[36] = p.state.MTU<<4 | p.state.SML
	data[37] = 0x10 | p.initType
	data[41] = MTU4096
	data[42] = p.vlStallLife
	data[43] = 0x10 // one operational data VL, no switch partition fields
	data[50] = GIDCapacity
	data[51] = p.state.SubnetTimeout
	if p.clientReregister {
		data[51] |= 0x80
	}
	data[52] = 18 // conservative software response-time exponent
	return data
}

func (p *Port) setPortInfo(request []byte) error {
	data := request[64:128]
	next := p.state
	// This profile does not implement M_Key protection/leases or LMC aliases.
	if binary.BigEndian.Uint64(data[:8]) != 0 || binary.BigEndian.Uint16(data[26:28]) != 0 || data[34] != 0 {
		return p.reject(request, StatusInvalidField, "M_Key protection, leases, and LMC aliases are unsupported")
	}
	if data[29] != 0 && data[29] != 1 && data[29] != 0xff {
		return p.reject(request, StatusInvalidField, "Unsupported InfiniBand link width", "width mask", fmt.Sprintf("%#x", data[29]))
	}
	if speed := data[35] & 15; speed != 0 && speed != 1 && speed != 15 {
		return p.reject(request, StatusInvalidField, "Unsupported InfiniBand link speed", "speed mask", fmt.Sprintf("%#x", speed))
	}
	if data[43]&15 != 0 || data[43]>>4 > 1 {
		return p.reject(request, StatusInvalidField, "Unsupported virtual-lane or switch partition configuration")
	}
	if data[51]&0x60 != 0 {
		return p.reject(request, StatusInvalidField, "Unsupported multicast P_Key trap suppression")
	}
	next.SubnetPrefix = binary.BigEndian.Uint64(data[8:16])
	next.LID, next.SMLID = binary.BigEndian.Uint16(data[16:18]), binary.BigEndian.Uint16(data[18:20])
	if next.SubnetPrefix == 0 || next.LID > 0xbfff || next.SMLID > 0xbfff {
		return p.reject(request, StatusInvalidField, "Invalid InfiniBand subnet addressing", "LID", fmt.Sprintf("%#x", next.LID), "SM LID", fmt.Sprintf("%#x", next.SMLID), "subnet prefix", fmt.Sprintf("%016x", next.SubnetPrefix))
	}
	if mtu := data[36] >> 4; mtu != 0 {
		if mtu > MTU4096 {
			return p.reject(request, StatusInvalidField, "InfiniBand MTU exceeds port capability", "MTU enumeration", fmt.Sprint(mtu), "maximum enumeration", fmt.Sprint(MTU4096))
		}
		next.MTU = mtu
	}
	next.SML, next.SubnetTimeout = data[36]&15, data[51]&31
	state, physical := data[32]&15, data[33]>>4
	if state > StateActive || (physical != 0 && physical != PhysicalPolling && physical != PhysicalDisabled && physical != PhysicalLinkUp) {
		return p.reject(request, StatusInvalidField, "Unsupported InfiniBand port state", "logical state", fmt.Sprint(state), "physical state", fmt.Sprint(physical))
	}
	if physical == PhysicalLinkUp && (!next.Connected || next.PhysicalState != PhysicalLinkUp) {
		return p.reject(request, StatusInvalidField, "InfiniBand link-up state must reflect the connected, enabled port")
	}
	if physical == PhysicalDisabled {
		if state != 0 && state != StateDown {
			return p.reject(request, StatusInvalidField, "Disabled InfiniBand port must be DOWN")
		}
		next.State, next.PhysicalState = StateDown, PhysicalDisabled
	} else {
		if physical == PhysicalPolling && next.PhysicalState == PhysicalDisabled {
			next.PhysicalState = PhysicalPolling
			if next.Connected {
				next.State, next.PhysicalState = StateInit, PhysicalLinkUp
			}
		}
		if state != 0 && state != next.State {
			switch state {
			case StateDown:
				next.State = StateDown
			case StateInit:
				if !next.Connected || next.PhysicalState != PhysicalLinkUp {
					return p.reject(request, StatusInvalidField, "InfiniBand INIT requires a connected link")
				}
				next.State = StateInit
			case StateArmed:
				if next.State != StateInit && next.State != StateActive {
					return p.reject(request, StatusInvalidField, "InfiniBand ARMED requires INIT or ACTIVE", "current state", fmt.Sprint(next.State))
				}
				next.State = StateArmed
			case StateActive:
				if next.State != StateArmed {
					return p.reject(request, StatusInvalidField, "InfiniBand ACTIVE requires ARMED", "current state", fmt.Sprint(next.State))
				}
				next.State = StateActive
			}
		}
	}
	if next.State == StateArmed || next.State == StateActive {
		if !next.Connected || next.PhysicalState != PhysicalLinkUp || next.LID == 0 || next.SMLID == 0 {
			return p.reject(request, StatusInvalidField, "InfiniBand activation requires a connected, addressed port", "LID", fmt.Sprintf("%#x", next.LID), "SM LID", fmt.Sprintf("%#x", next.SMLID))
		}
	}
	linkDown := data[33] & 15
	if linkDown != 0 && linkDown != PhysicalPolling && linkDown != PhysicalDisabled {
		return p.reject(request, StatusInvalidField, "Unsupported InfiniBand link-down default", "state", fmt.Sprint(linkDown))
	}
	// Publish only after all fields validate. Capabilities and identity are
	// read-only; IsSM is changed through the local driver's capability command.
	p.state = next
	if linkDown != 0 {
		p.linkDownDefault = linkDown
	}
	p.vlStallLife = data[42]
	p.initType = data[37] & 15
	p.clientReregister = data[51]&0x80 != 0
	return nil
}
