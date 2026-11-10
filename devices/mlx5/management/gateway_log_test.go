// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package management

import (
	"encoding/binary"
	"fmt"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/NVIDIA/vmctl/pkg/device"
)

// logPeers is an authority stub. It replies to each request with status and,
// when support is nonzero, sets reply data word 1 to support. It does not
// reply when silent is set.
type logPeers struct {
	authority bool
	full      bool
	silent    bool
	status    byte
	support   uint32
	inbox     []device.Message
}

func (p *logPeers) List() []device.PeerInfo {
	if !p.authority {
		return []device.PeerInfo{{ID: "host", Port: "host", Connected: true}}
	}
	return []device.PeerInfo{{ID: "dpu", Port: "dpu", Connected: true}}
}
func (p *logPeers) TrySend(to device.PeerID, data []byte) device.SendResult {
	if p.full {
		return device.SendFull
	}
	if p.silent {
		return device.SendQueued
	}
	f, valid := Decode(data)
	if !valid {
		panic("invalid test frame")
	}
	f.SetReply()
	f[24+2] = p.status
	f[24+6] |= 0x80
	if p.support != 0 {
		binary.BigEndian.PutUint32(f[24+20+4:], p.support)
	}
	p.inbox = append(p.inbox, device.Message{From: to, Data: append([]byte(nil), f[:]...)})
	return device.SendQueued
}
func (p *logPeers) TryReceive() (device.Message, bool) {
	if len(p.inbox) == 0 {
		return device.Message{}, false
	}
	m := p.inbox[0]
	p.inbox = p.inbox[1:]
	return m, true
}

func logGateway(peers device.Peers) (*Gateway, *[]string) {
	g := NewGateway(peers)
	lines := new([]string)
	g.Log = func(format string, args ...any) { *lines = append(*lines, fmt.Sprintf(format, args...)) }
	g.Write(12, g.Read(8, 4), 4) // take the VSC semaphore
	return g, lines
}

func vscRead(g *Gateway, space, address uint32) uint32 {
	g.Write(4, uint64(space), 4)
	g.Write(16, uint64(address), 4)
	return uint32(g.Read(20, 4))
}

func vscWrite(g *Gateway, space, address, value uint32) {
	g.Write(4, uint64(space), 4)
	g.Write(20, uint64(value), 4)
	g.Write(16, uint64(address|1<<31), 4)
}

// icmd writes mailbox to the ICMD mailbox, submits opcode and returns the
// command word after one poll. The ICMD semaphore is released afterwards.
func icmd(g *Gateway, opcode uint32, mailbox []byte) uint32 {
	vscWrite(g, 10, 0, 1)
	for i := 0; i+4 <= len(mailbox); i += 4 {
		vscWrite(g, 1, 0x100000+uint32(i), binary.BigEndian.Uint32(mailbox[i:]))
	}
	vscWrite(g, 1, 0, opcode<<16|1)
	command := vscRead(g, 1, 0)
	if command&1 == 0 {
		vscWrite(g, 10, 0, 0)
	}
	return command
}

func registerMailbox(reg uint16, method byte, data []byte) []byte {
	b := make([]byte, 20+len(data))
	binary.BigEndian.PutUint16(b, 0x0804)
	binary.BigEndian.PutUint16(b[4:], reg)
	b[6], b[7] = method, 1
	binary.BigEndian.PutUint16(b[16:], 0x1800|uint16((len(data)+4)/4))
	copy(b[20:], data)
	return b
}

func words(values ...uint32) []byte {
	b := make([]byte, 4*len(values))
	for i, v := range values {
		binary.BigEndian.PutUint32(b[4*i:], v)
	}
	return b
}

func TestGatewayLogsUnservedAccessesOnce(t *testing.T) {
	g, lines := logGateway(nil)
	vscRead(g, 2, 0xf0014)        // modeled hw_id
	vscRead(g, 2, 0xf0018)        // unmodeled
	vscRead(g, 2, 0xf0018)        // repeated: logged once
	vscWrite(g, 2, 0xf0018, 0x55) // unmodeled write
	vscWrite(g, 2, 0xf0018, 0x66) // repeated: logged once, value not logged
	g.Write(4, 7, 4)              // unsupported space
	want := []string{
		"VSC space 0x2 read 0xf0018 not modeled; returned 0",
		"VSC space 0x2 write 0xf0018 not modeled; ignored",
		"VSC space 0x7 not supported; reads return 0 and writes are ignored",
	}
	if strings.Join(*lines, "\n") != strings.Join(want, "\n") {
		t.Fatalf("log = %q", *lines)
	}
}

// A CR-space sweep produced one line and one map entry per address. It now
// produces at most gatewayLogLimit lines and one suppression line, and leaves
// the unsupported-space and ICMD budgets intact.
func TestGatewayLogIsBoundedForCRSpaceSweep(t *testing.T) {
	g, lines := logGateway(nil)
	for address := uint32(0); address < 0x10000; address += 4 {
		vscRead(g, 2, address)
		vscWrite(g, 2, address, address)
	}
	t.Logf("64 KiB CR-space read and write sweep: %d log lines, %d keys", len(*lines), len(g.logged))
	if len(*lines) != gatewayLogLimit+1 || len(g.logged) != gatewayLogLimit {
		t.Fatalf("sweep logged %d lines and %d keys", len(*lines), len(g.logged))
	}
	if last := (*lines)[gatewayLogLimit]; last != "further unmodeled VSC accesses not logged (limit 32)" {
		t.Fatalf("suppression line = %q", last)
	}
	g.Write(4, 7, 4)
	icmd(g, 0x1234, nil)
	if after := (*lines)[gatewayLogLimit+1:]; len(after) != 2 || !strings.Contains(after[0], "VSC space 0x7 not supported") || !strings.Contains(after[1], "ICMD opcode 0x1234") {
		t.Fatalf("other classes after sweep: %q", after)
	}
}

func TestGatewayLogsUnsupportedSpaceOnceNotPerAddress(t *testing.T) {
	for _, space := range []uint32{4, 7, 0xffff} { // space 4 has no preboot callbacks here
		g, lines := logGateway(nil)
		for address := uint32(0); address < 0x1000; address += 4 {
			vscRead(g, space, address)
			vscWrite(g, space, address, 1)
		}
		t.Logf("space %#x, 1024 reads and 1024 writes: %d log lines", space, len(*lines))
		want := fmt.Sprintf("VSC space %#x not supported; reads return 0 and writes are ignored", space)
		if len(*lines) != 1 || (*lines)[0] != want {
			t.Fatalf("space %#x: log = %q", space, *lines)
		}
	}
}

func TestGatewayLogsRegisterStatusNamingNVTLV(t *testing.T) {
	const kind, header = 0x00000123, 0x03000204
	for _, test := range []struct {
		name   string
		reg    uint16
		method byte
		data   []byte
		want   string
	}{
		{"MNVDA", 0x9024, 2, words(header, kind, 0, 0), "ICMD register 0x9024 method 2: register status 0x4 (hdr 0x03000204 tlv 0x00000123)"},
		{"MNVDI", 0x9025, 2, words(header, kind, 0), "ICMD register 0x9025 method 2: register status 0x4 (hdr 0x03000204 tlv 0x00000123)"},
		{"MNVQC", 0x9030, 1, words(kind, 0xa5a5a5a5), "ICMD register 0x9030 method 1: register status 0x4 (tlv 0x00000123)"},
		// 0x9028 is MFRL, which carries no NV TLV.
		{"MFRL", 0x9028, 1, words(header, kind), "ICMD register 0x9028 method 1: register status 0x4"},
		{"MNVGC", 0x9034, 1, make([]byte, 16), "ICMD register 0x9034 method 1: register status 0x4"},
	} {
		t.Run(test.name, func(t *testing.T) {
			g, lines := logGateway(&logPeers{authority: true, status: 4})
			mailbox := registerMailbox(test.reg, test.method, test.data)
			if command := icmd(g, 0x9001, mailbox); command&0xffff != 0 {
				t.Fatalf("command = %#x", command)
			}
			icmd(g, 0x9001, mailbox) // identical failure: logged once
			if len(*lines) != 1 || (*lines)[0] != test.want {
				t.Fatalf("log = %q", *lines)
			}
		})
	}
}

func TestGatewayLogsEachDistinctRegisterFailureOnce(t *testing.T) {
	peers := &logPeers{authority: true, status: 4}
	g, lines := logGateway(peers)
	nv := func(kind uint32) []byte { return registerMailbox(0x9024, 2, words(0x03000204, kind, 0, 0)) }
	icmd(g, 0x9001, nv(1))
	icmd(g, 0x9001, nv(1))
	icmd(g, 0x9001, nv(2)) // another TLV
	peers.status = 3
	icmd(g, 0x9001, nv(2)) // another status
	// another method
	icmd(g, 0x9001, registerMailbox(0x9024, 1, words(0x03000204, 2, 0, 0)))
	// another access mode (CURRENT): the header differs only in bits 22-23
	icmd(g, 0x9001, registerMailbox(0x9024, 1, words(0x03000204|1<<22, 2, 0, 0)))
	// another length, same access mode: the full header is not in the key
	icmd(g, 0x9001, registerMailbox(0x9024, 1, words(0x03000208|1<<22, 2, 0, 0)))
	peers.status = 0
	icmd(g, 0x9001, nv(3)) // success
	if len(*lines) != 5 || !strings.Contains((*lines)[4], "hdr 0x03400204") {
		t.Fatalf("log = %q", *lines)
	}
}

func TestGatewayLogsICMDFailuresOnce(t *testing.T) {
	valid := registerMailbox(0x9034, 1, make([]byte, 16))
	for _, test := range []struct {
		name    string
		peers   *logPeers
		opcode  uint32
		mailbox []byte
		status  uint32
		want    string
	}{
		{"opcode", &logPeers{authority: true}, 0x1234, valid, icmdStatusUnsupported, "ICMD opcode 0x1234 not supported (status 7)"},
		{"no authority", &logPeers{}, 0x9001, valid, icmdStatusNoAuthority, "ICMD register 0x9034 method 1: no authority peer (status 6)"},
		{"authority queue full", &logPeers{authority: true, full: true}, 0x9001, valid, icmdStatusNoAuthority, `ICMD register 0x9034 method 1: authority "dpu" queue full (status 6)`},
	} {
		t.Run(test.name, func(t *testing.T) {
			g, lines := logGateway(test.peers)
			for range 3 {
				if command := icmd(g, test.opcode, test.mailbox); command&0xffff != test.status<<8 {
					t.Fatalf("command = %#x", command)
				}
			}
			if len(*lines) != 1 || (*lines)[0] != test.want {
				t.Fatalf("log = %q", *lines)
			}
		})
	}
}

// No authority peer and a full authority queue are distinct events: the first
// does not suppress the second for the same register and method.
func TestGatewayLogsNoAuthorityAndQueueFullSeparately(t *testing.T) {
	peers := &logPeers{}
	g, lines := logGateway(peers)
	mailbox := registerMailbox(0x9034, 1, make([]byte, 16))
	icmd(g, 0x9001, mailbox)
	icmd(g, 0x9001, mailbox)
	peers.authority, peers.full = true, true
	icmd(g, 0x9001, mailbox)
	icmd(g, 0x9001, mailbox)
	want := []string{
		"ICMD register 0x9034 method 1: no authority peer (status 6)",
		`ICMD register 0x9034 method 1: authority "dpu" queue full (status 6)`,
	}
	if strings.Join(*lines, "\n") != strings.Join(want, "\n") {
		t.Fatalf("log = %q", *lines)
	}
}

// Authority failures have their own budget. Register status failures that use
// up the ICMD request budget do not hide a later timeout or missing authority.
func TestGatewayLogsAuthorityFailuresAfterRegisterStatusBudget(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		peers := &logPeers{authority: true, status: 4}
		g, lines := logGateway(peers)
		for kind := range uint32(gatewayLogLimit + 8) {
			icmd(g, 0x9001, registerMailbox(0x9024, 2, words(0x03000204, kind, 0, 0)))
		}
		if len(*lines) != gatewayLogLimit+1 || (*lines)[gatewayLogLimit] != "further ICMD request failures not logged (limit 32)" {
			t.Fatalf("register status lines = %d, last %q", len(*lines), (*lines)[len(*lines)-1])
		}
		mailbox := registerMailbox(0x9034, 1, make([]byte, 16))
		peers.silent = true
		if icmd(g, 0x9001, mailbox)&1 == 0 {
			t.Fatal("completed without a reply")
		}
		time.Sleep(3 * time.Second)
		if command := vscRead(g, 1, 0); command&0xffff != icmdStatusNoAuthority<<8 {
			t.Fatalf("command = %#x", command)
		}
		vscWrite(g, 10, 0, 0)
		peers.silent, peers.full = false, true
		icmd(g, 0x9001, mailbox)
		peers.authority = false
		icmd(g, 0x9001, mailbox)
		want := []string{
			"ICMD register 0x9034 method 1: authority timed out (status 6)",
			`ICMD register 0x9034 method 1: authority "dpu" queue full (status 6)`,
			"ICMD register 0x9034 method 1: no authority peer (status 6)",
		}
		if after := (*lines)[gatewayLogLimit+1:]; strings.Join(after, "\n") != strings.Join(want, "\n") {
			t.Fatalf("authority lines = %q", after)
		}
	})
}

func TestGatewayInvalidRequestLogOmitsPayload(t *testing.T) {
	g, lines := logGateway(&logPeers{authority: true})
	payload := words(0xa5a5a5a5, 0xa5a5a5a5, 0xa5a5a5a5, 0xa5a5a5a5)
	mailbox := registerMailbox(0x9024, 2, payload)
	mailbox[19] = 1 // reserved register TLV bits make the request invalid
	for range 3 {
		if command := icmd(g, 0x9001, mailbox); command&0xffff != icmdStatusInvalidRequest<<8 {
			t.Fatalf("command = %#x", command)
		}
	}
	want := fmt.Sprintf("ICMD register request invalid (status 3): headers %x", mailbox[:20])
	if len(*lines) != 1 || (*lines)[0] != want || strings.Contains((*lines)[0], "a5") {
		t.Fatalf("log = %q", *lines)
	}
}

func TestGatewayLogsAuthorityTimeoutOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g, lines := logGateway(&logPeers{authority: true, silent: true})
		mailbox := registerMailbox(0x9034, 1, make([]byte, 16))
		for range 2 {
			if icmd(g, 0x9001, mailbox)&1 == 0 {
				t.Fatal("completed without a reply")
			}
			time.Sleep(3 * time.Second)
			if command := vscRead(g, 1, 0); command&0xffff != icmdStatusNoAuthority<<8 {
				t.Fatalf("command = %#x", command)
			}
			vscWrite(g, 10, 0, 0)
		}
		if len(*lines) != 1 || (*lines)[0] != "ICMD register 0x9034 method 1: authority timed out (status 6)" {
			t.Fatalf("log = %q", *lines)
		}
	})
}

// MNVQC success goes only to Debug, once per reply, with the support word
// from the reply.
func TestGatewayLogsMNVQCSupportOnlyAtDebug(t *testing.T) {
	g, lines := logGateway(&logPeers{authority: true, support: 0x13})
	query := func(kind uint32) { icmd(g, 0x9001, registerMailbox(0x9030, 1, words(kind, 0))) }
	query(0x123)
	if len(*lines) != 0 {
		t.Fatalf("log = %q", *lines)
	}
	var debug []string
	g.Debug = func(format string, args ...any) { debug = append(debug, fmt.Sprintf(format, args...)) }
	query(0x123)
	query(0x123)
	query(0x124)
	want := []string{
		"MNVQC tlv 0x00000123 support 0x00000013",
		"MNVQC tlv 0x00000123 support 0x00000013",
		"MNVQC tlv 0x00000124 support 0x00000013",
	}
	if len(*lines) != 0 || strings.Join(debug, "\n") != strings.Join(want, "\n") {
		t.Fatalf("log = %q, debug = %q", *lines, debug)
	}
}

// Debug is not limited: a full mlxconfig query of more than gatewayLogLimit
// TLVs is logged in full.
func TestGatewayDebugMNVQCIsNotLimited(t *testing.T) {
	g, lines := logGateway(&logPeers{authority: true})
	debug := 0
	g.Debug = func(string, ...any) { debug++ }
	for kind := range uint32(4 * gatewayLogLimit) {
		icmd(g, 0x9001, registerMailbox(0x9030, 1, words(kind, 0)))
	}
	if len(*lines) != 0 || debug != 4*gatewayLogLimit || len(g.logged) != 0 {
		t.Fatalf("log = %q, debug lines = %d, keys = %d", *lines, debug, len(g.logged))
	}
}

func TestGatewayLogDoesNotAllocate(t *testing.T) {
	g := NewGateway(nil)
	g.Write(12, g.Read(8, 4), 4)
	g.Write(4, 2, 4)
	read := func() { g.Write(16, 0xf0018, 4) }
	if allocs := testing.AllocsPerRun(100, read); allocs != 0 {
		t.Fatalf("unmodeled read without Log: %v allocations", allocs)
	}
	g.Log = func(string, ...any) {}
	read()
	if allocs := testing.AllocsPerRun(100, read); allocs != 0 {
		t.Fatalf("repeated unmodeled read with Log: %v allocations", allocs)
	}
}

func TestGatewayRepeatedFailuresDoNotAllocate(t *testing.T) {
	for _, test := range []struct {
		name   string
		access func(*Gateway)
	}{
		{"unsupported space read", func(g *Gateway) { vscRead(g, 7, 0x10) }},
		{"unsupported space write", func(g *Gateway) { vscWrite(g, 7, 0x10, 1) }},
		{"ICMD opcode failure", func(g *Gateway) { icmd(g, 0x1234, nil) }},
	} {
		t.Run(test.name, func(t *testing.T) {
			for _, logged := range []bool{false, true} {
				g := NewGateway(nil)
				g.Write(12, g.Read(8, 4), 4)
				lines := 0
				if logged {
					g.Log = func(string, ...any) { lines++ }
				}
				access := func() { test.access(g) }
				access()
				if allocs := testing.AllocsPerRun(100, access); allocs != 0 {
					t.Fatalf("Log set %v: %v allocations", logged, allocs)
				}
				if logged && lines != 1 {
					t.Fatalf("Log set: %d lines", lines)
				}
			}
		})
	}
}

// Reset does not restart the log budget, so a reset loop cannot repeat lines.
func TestGatewayResetKeepsLogState(t *testing.T) {
	g, lines := logGateway(nil)
	vscRead(g, 2, 0xf0018)
	g.Reset()
	g.Write(12, g.Read(8, 4), 4)
	vscRead(g, 2, 0xf0018)
	if len(*lines) != 1 {
		t.Fatalf("log = %q", *lines)
	}
}
