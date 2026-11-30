// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package management

import (
	"encoding/binary"
	"time"

	"github.com/NVIDIA/vmctl/pkg/device"
)

// icmdIdleTimeout bounds an abandoned MFT transaction, not its total duration.
// Active mailbox traffic renews ownership. This exceeds the two-second command
// response deadline and permits recovery after a caller is killed by its probe.
const icmdIdleTimeout = 10 * time.Second

// ICMD completion status values the gateway reports for requests it does not
// forward or that the authority does not answer. MFT reports them as an ICMD
// failure; the register status of a forwarded request is in the mailbox.
const (
	icmdStatusInvalidRequest = 3
	icmdStatusNoAuthority    = 6
	icmdStatusUnsupported    = 7
)

// Registers whose request data starts with an NV configuration TLV identity.
const (
	registerMNVDA = 0x9024 // NV data access: data[0:4] NV header, data[4:8] TLV type.
	registerMNVDI = 0x9025 // NV data invalidate: same header and TLV type layout as MNVDA.
	registerMNVQC = 0x9030 // NV query capability: data[0:4] TLV type, data[4:8] support.
)

// gatewayLogLimit bounds the distinct events logged per class over the life of
// a gateway. A sweep of CR-space or a looping tool produces many distinct
// events; after the limit, one line reports that further events are not logged.
const gatewayLogLimit = 32

type logEvent uint8

const (
	logUnsupportedSpace logEvent = iota
	logUnmodeledRead
	logUnmodeledWrite
	logUnsupportedOpcode
	logInvalidRequest
	logNoAuthority
	logAuthoritySend
	logTimeout
	logRegisterStatus
)

// logClass groups events that share one budget, so that a CR-space sweep does
// not use the budget for unsupported spaces or ICMD failures. Authority
// failures have their own budget: routine register status failures early in
// the life of a VM must not hide a later authority outage.
type logClass uint8

const (
	logSpace logClass = iota
	logAccess
	logICMD
	logAuthority
	logClasses
)

var logClassNames = [logClasses]string{
	logSpace:     "unsupported VSC spaces",
	logAccess:    "unmodeled VSC accesses",
	logICMD:      "ICMD request failures",
	logAuthority: "ICMD authority failures",
}

func (e logEvent) class() logClass {
	switch e {
	case logUnsupportedSpace:
		return logSpace
	case logUnmodeledRead, logUnmodeledWrite:
		return logAccess
	case logNoAuthority, logAuthoritySend, logTimeout:
		return logAuthority
	}
	return logICMD
}

// logKey is one distinct logged event. Unused fields stay zero.
type logKey struct {
	event          logEvent
	space, address uint32 // VSC space and address, ICMD opcode, or NV access mode and TLV type
	register       uint16
	method, status byte // status is the register status or the send result
}

// Gateway implements the functional VSC, CR-space identity, ICMD semaphore and
// register-access command mailbox consumed by unmodified MFT. Persistent
// registers are executed by the primary DPU, never cached as client firmware state.
type Gateway struct {
	peers                                   device.Peers
	space, ticket, semaphore, address, data uint32
	icmdSemaphore, command                  uint32
	mailbox                                 [MailboxSize]byte
	sequence, pending                       uint64
	destination                             device.PeerID
	deadline                                time.Time
	icmdActivity                            time.Time
	// Trace observes a complete submitted register request, when enabled.
	Trace func([]byte)
	// Preboot exposes the NIC's Ethernet boot registers in VSC address space 4.
	// These callbacks share the frontend's serialized device context.
	PrebootRead  func(uint32) uint32
	PrebootWrite func(uint32, uint32)
	// Log, when set, reports gateway accesses the model does not serve and
	// ICMD requests that fail: an unsupported opcode, an invalid register
	// request, no authority peer, a failed send to the authority, no reply, or
	// a nonzero register status. Each distinct event is reported once; an
	// unsupported VSC space is reported once for the space, not per address.
	// At most gatewayLogLimit events are reported per class. Register payloads
	// are not logged.
	Log func(format string, args ...any)
	// Debug, when set, reports each successful MNVQC reply. It is not
	// deduplicated or limited and keeps no state: the host sets it only at
	// log_level=debug, where Trace also logs each request, and a dedup key
	// per guest-chosen TLV type would let a guest grow memory without bound.
	Debug func(format string, args ...any)
	// logged and logCounts are not cleared by Reset: a guest that resets the
	// function in a loop must not restart the log budget.
	logged    map[logKey]struct{}
	logCounts [logClasses]int
}

// shouldLog reports whether to log the event key through sink. It is false
// when sink is nil, when key was logged before, or when the class limit is
// spent; the first event over the limit logs one suppression line. Callers
// call it before formatting, so that a nil sink or a repeated event costs no
// allocation.
func (g *Gateway) shouldLog(sink func(string, ...any), key logKey) bool {
	if sink == nil {
		return false
	}
	if _, seen := g.logged[key]; seen {
		return false
	}
	class := key.event.class()
	if g.logCounts[class] >= gatewayLogLimit {
		if g.logCounts[class] == gatewayLogLimit {
			g.logCounts[class]++
			sink("further %s not logged (limit %d)", logClassNames[class], gatewayLogLimit)
		}
		return false
	}
	if g.logged == nil {
		g.logged = make(map[logKey]struct{})
	}
	g.logged[key] = struct{}{}
	g.logCounts[class]++
	return true
}

func NewGateway(peers device.Peers) *Gateway {
	return &Gateway{peers: peers, sequence: uint64(time.Now().UnixNano())}
}
func (g *Gateway) Reset() {
	g.space, g.ticket, g.semaphore, g.address, g.data = 0, 0, 0, 0, 0
	g.icmdSemaphore, g.command, g.pending, g.destination = 0, 0, 0, ""
	clear(g.mailbox[:])
	g.icmdActivity = time.Time{}
}
func (g *Gateway) Read(offset uint64, size uint32) uint64 {
	if (size != 1 && size != 2 && size != 4) || offset%uint64(size) != 0 || offset+uint64(size) > 24 {
		return 0
	}
	var v uint32
	switch offset &^ 3 {
	case 0: // functional VSC type 0; bytes 0–2 are supplied by PCI frontend.
	case 4:
		v = g.space
		if g.spaceSupported() {
			v |= 1 << 29
		}
	case 8:
		g.ticket++
		if g.ticket == 0 {
			g.ticket++
		}
		v = g.ticket
	case 12:
		v = g.semaphore
	case 16:
		v = g.address
	case 20:
		v = g.data
	}
	return uint64(v>>(8*(offset%4))) & (uint64(1)<<(size*8) - 1)
}
func (g *Gateway) Write(offset, value uint64, size uint32) {
	// The space selector is a 16-bit field; firmware drivers need not write
	// the adjacent, read-only status bytes.
	if offset == 4 && size == 2 {
		g.space = uint32(value & 0xffff)
		g.noteSpace()
		return
	}
	if size != 4 || offset%4 != 0 {
		return
	}
	v := uint32(value & 0xffffffff)
	switch offset {
	case 4:
		g.space = v & 0xffff
		g.noteSpace()
	case 12:
		if v == 0 || g.semaphore == 0 {
			g.semaphore = v
		}
	case 20:
		g.data = v
	case 16:
		g.address = v
		if g.semaphore == 0 || v&0x3 != 0 {
			g.address ^= 1 << 31
			g.address |= 1 << 30
			return
		}
		address := v & 0x3fffffff
		if v&(1<<31) != 0 {
			g.writeSpace(address, g.data)
		} else {
			g.data = g.readSpace(address)
		}
		g.address ^= 1 << 31
	}
}

// requestRegister names the register and method in the mailbox, request or reply.
func (g *Gateway) requestRegister() (uint16, byte) {
	return binary.BigEndian.Uint16(g.mailbox[4:6]), g.mailbox[6] & 0x7f
}

func (g *Gateway) spaceSupported() bool {
	switch g.space {
	case 1, 2, 3, 10:
		return true
	case 4:
		return g.PrebootRead != nil && g.PrebootWrite != nil
	}
	return false
}

// noteSpace logs an unsupported VSC space once. Accesses in that space are
// not logged per address.
func (g *Gateway) noteSpace() {
	if !g.spaceSupported() && g.shouldLog(g.Log, logKey{event: logUnsupportedSpace, space: g.space}) {
		g.Log("VSC space %#x not supported; reads return 0 and writes are ignored", g.space)
	}
}

// noteUnmodeled logs an access to an address the model does not serve in a
// supported space, or the unsupported space itself.
func (g *Gateway) noteUnmodeled(event logEvent, address uint32) {
	if g.Log == nil {
		return
	}
	if !g.spaceSupported() {
		g.noteSpace()
		return
	}
	if !g.shouldLog(g.Log, logKey{event: event, space: g.space, address: address}) {
		return
	}
	operation, result := "read", "returned 0"
	if event == logUnmodeledWrite {
		operation, result = "write", "ignored"
	}
	g.Log("VSC space %#x %s %#x not modeled; %s", g.space, operation, address, result)
}

func (g *Gateway) readSpace(address uint32) uint32 {
	g.expireICMD()
	switch g.space {
	case 4:
		if g.PrebootRead != nil {
			return g.PrebootRead(address)
		}
	case 2:
		switch address {
		case 0xf0014:
			return 0x214
		case 0xb5f04:
			return 0
		}
	case 10:
		if address == 0 {
			return g.icmdSemaphore
		}
	case 1, 3:
		g.touchICMD(address)
		switch address {
		case 0:
			g.poll()
			return g.command
		case 0x1000:
			return MailboxSize
		case 0x1008:
			return 0
		}
		if address >= 0x100000 && address <= 0x100000+MailboxSize-4 {
			return binary.BigEndian.Uint32(g.mailbox[address-0x100000:])
		}
	}
	g.noteUnmodeled(logUnmodeledRead, address)
	return 0
}
func (g *Gateway) writeSpace(address, value uint32) {
	g.expireICMD()
	switch g.space {
	case 4:
		if g.PrebootWrite != nil {
			g.PrebootWrite(address, value)
		} else {
			g.noteUnmodeled(logUnmodeledWrite, address)
		}
	case 10:
		if address == 0 && (value == 0 || g.icmdSemaphore == 0) {
			g.icmdSemaphore = value
			g.icmdActivity = time.Now()
			if value == 0 && g.pending != 0 {
				g.pending, g.command = 0, 0
				clear(g.mailbox[:])
			}
		}
	case 1, 3:
		if g.icmdSemaphore == 0 || g.command&1 != 0 {
			return
		}
		g.touchICMD(address)
		if address == 0 {
			g.command = value & 0xffff0001
			if value&1 != 0 {
				g.submit()
			}
		} else if address >= 0x100000 && address <= 0x100000+MailboxSize-4 {
			binary.BigEndian.PutUint32(g.mailbox[address-0x100000:], value)
		}
	default:
		g.noteUnmodeled(logUnmodeledWrite, address)
	}
}

// Semaphore polling is not owner activity: otherwise a waiting contender
// would keep an abandoned lock alive forever. Only command/mailbox accesses
// under an acquired ICMD semaphore renew the idle deadline.
func (g *Gateway) touchICMD(address uint32) {
	if g.icmdSemaphore != 0 && (address == 0 || address >= 0x100000 && address <= 0x100000+MailboxSize-4) {
		g.icmdActivity = time.Now()
	}
}

func (g *Gateway) expireICMD() {
	if g.icmdSemaphore == 0 || time.Since(g.icmdActivity) < icmdIdleTimeout {
		return
	}
	// Invalidate the old correlation ID before admitting another owner. Late
	// replies are discarded by poll; never replay a possibly applied NV write.
	g.icmdSemaphore, g.pending, g.command, g.destination = 0, 0, 0, ""
	g.icmdActivity = time.Time{}
	clear(g.mailbox[:])
}

func (g *Gateway) submit() {
	if opcode := g.command >> 16; opcode != 0x9001 {
		if g.shouldLog(g.Log, logKey{event: logUnsupportedOpcode, address: opcode}) {
			g.Log("ICMD opcode %#x not supported (status %d)", opcode, icmdStatusUnsupported)
		}
		g.complete(icmdStatusUnsupported)
		return
	}
	if _, _, _, valid := RegisterRequest(g.mailbox[:]); !valid {
		reg, method := g.requestRegister()
		if g.shouldLog(g.Log, logKey{event: logInvalidRequest, register: reg, method: method}) {
			// Bytes 0-19 are the operation TLV and the register TLV header.
			// The register payload starts at byte 20 and is not logged.
			g.Log("ICMD register request invalid (status %d): headers %x", icmdStatusInvalidRequest, g.mailbox[:20])
		}
		g.complete(icmdStatusInvalidRequest)
		return
	}
	if g.Trace != nil {
		g.Trace(g.mailbox[:])
	}
	g.sequence++
	if g.sequence == 0 {
		g.sequence++
	}
	f := NewFrame(g.sequence, g.mailbox[:])
	g.destination = authorityPeer(g.peers)
	if g.destination == "" {
		reg, method := g.requestRegister()
		if g.shouldLog(g.Log, logKey{event: logNoAuthority, register: reg, method: method}) {
			g.Log("ICMD register %#x method %d: no authority peer (status %d)", reg, method, icmdStatusNoAuthority)
		}
		g.complete(icmdStatusNoAuthority)
		return
	}
	if result := g.peers.TrySend(g.destination, f[:]); result != device.SendQueued {
		reg, method := g.requestRegister()
		if g.shouldLog(g.Log, logKey{event: logAuthoritySend, register: reg, method: method, status: byte(result)}) {
			g.Log("ICMD register %#x method %d: authority %q %s (status %d)", reg, method, g.destination, sendFailure(result), icmdStatusNoAuthority)
		}
		g.complete(icmdStatusNoAuthority)
		return
	}
	g.pending, g.deadline = f.ID(), time.Now().Add(2*time.Second)
}

// sendFailure describes a TrySend result other than SendQueued.
func sendFailure(result device.SendResult) string {
	switch result {
	case device.SendFull:
		return "queue full"
	case device.SendDisconnected:
		return "disconnected"
	case device.SendUnauthorized:
		return "not authorized"
	}
	return "rejected the request"
}

func (g *Gateway) complete(status uint32) {
	g.pending = 0
	g.command = g.command&0xffff0000 | status<<8
}
func (g *Gateway) poll() {
	if g.pending == 0 {
		return
	}
	for range 64 {
		message, ok := g.peers.TryReceive()
		if !ok {
			break
		}
		f, valid := Decode(message.Data)
		if !valid || !f.Reply() || message.From != g.destination || f.ID() != g.pending {
			continue
		}
		copy(g.mailbox[:], f[24:])
		g.noteReply()
		g.complete(0)
		return
	}
	if time.Now().After(g.deadline) {
		reg, method := g.requestRegister()
		if g.shouldLog(g.Log, logKey{event: logTimeout, register: reg, method: method}) {
			g.Log("ICMD register %#x method %d: authority timed out (status %d)", reg, method, icmdStatusNoAuthority)
		}
		g.complete(icmdStatusNoAuthority)
	}
}

// noteReply logs a register reply with a nonzero status and, at debug level,
// each MNVQC support reply. For the NV registers it names the TLV type, which
// is in the reply as it was in the request, and for MNVDA and MNVDI the key
// also holds the access mode, so a failed CURRENT read and a failed NEXT read
// of one TLV are logged separately.
func (g *Gateway) noteReply() {
	if g.Log == nil && g.Debug == nil {
		return
	}
	reg, method := g.requestRegister()
	status := g.mailbox[2]
	word := func(i int) uint32 { return binary.BigEndian.Uint32(g.mailbox[20+4*i:]) }
	if status == 0 {
		if reg == registerMNVQC && g.Debug != nil {
			g.Debug("MNVQC tlv %#08x support %#08x", word(0), word(1))
		}
		return
	}
	var mode, tlv uint32
	switch reg {
	case registerMNVDA, registerMNVDI:
		mode, tlv = word(0)>>22&3, word(1)
	case registerMNVQC:
		tlv = word(0)
	}
	if !g.shouldLog(g.Log, logKey{event: logRegisterStatus, register: reg, method: method, status: status, space: mode, address: tlv}) {
		return
	}
	switch reg {
	case registerMNVDA, registerMNVDI:
		g.Log("ICMD register %#x method %d: register status %#x (hdr %#08x tlv %#08x)", reg, method, status, word(0), tlv)
	case registerMNVQC:
		g.Log("ICMD register %#x method %d: register status %#x (tlv %#08x)", reg, method, status, tlv)
	default:
		g.Log("ICMD register %#x method %d: register status %#x", reg, method, status)
	}
}

// RegisterRequest validates the operation and register TLVs in the ICMD
// mailbox. Register payloads remain in their native big-endian wire format.
func RegisterRequest(b []byte) (uint16, byte, []byte, bool) {
	if len(b) < 20 || binary.BigEndian.Uint16(b[:2]) != 0x0804 || b[2] != 0 || b[3] != 0 || b[6] != 1 && b[6] != 2 || b[7] != 1 {
		return 0, 0, nil, false
	}
	tlv := binary.BigEndian.Uint16(b[16:18])
	n := int(tlv&0x7ff)*4 - 4
	if tlv>>11 != 3 || n <= 0 || n > 512 || 20+n > len(b) || binary.BigEndian.Uint16(b[18:20]) != 0 {
		return 0, 0, nil, false
	}
	return binary.BigEndian.Uint16(b[4:6]), b[6], b[20 : 20+n], true
}
