// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package docaflow_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"testing"

	"github.com/nvidia-dev/vmctl/devices/docaflow"
	"github.com/nvidia-dev/vmctl/internal/diagnostic"
)

// This consumer imports no mlx5 package and uses no firmware field IDs.
func TestIPv4RouteActions(t *testing.T) {
	for _, tagged := range []bool{false, true} {
		frame, ip := packet(false, tagged)
		before := bytes.Clone(frame)
		actions := []docaflow.Action{
			{Operation: docaflow.Set, Field: docaflow.DestinationMACUpper, Length: 32, Value: 0x02dca000},
			{Operation: docaflow.Set, Field: docaflow.DestinationMACLower, Length: 16, Value: 0x10},
			{Operation: docaflow.Set, Field: docaflow.SourceMACUpper, Length: 32, Value: 0x02dca000},
			{Operation: docaflow.Set, Field: docaflow.SourceMACLower, Length: 16, Value: 0x55},
			{Operation: docaflow.Add, Field: docaflow.IPv4TTL, Length: 8, Value: 255},
		}
		got, err := docaflow.Apply(frame, actions)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got[:12], []byte{2, 0xdc, 0xa0, 0, 0, 0x10, 2, 0xdc, 0xa0, 0, 0, 0x55}) || got[ip+8] != 63 {
			t.Fatalf("route = %x", got)
		}
		if fold(got[ip:ip+20]) != fold(frame[ip:ip+20]) || !bytes.Equal(got[ip+20:], frame[ip+20:]) || !bytes.Equal(frame, before) {
			t.Fatal("route changed checksum residual, transport bytes, or borrowed input")
		}
	}
}

func TestRewriteResiduals(t *testing.T) {
	for _, tcp := range []bool{false, true} {
		for _, tagged := range []bool{false, true} {
			for _, checksum := range []uint16{0, 1, 0x1234, 0xffff} {
				frame, ip := packet(tcp, tagged)
				port, cs := docaflow.UDPSourcePort, ip+26
				if tcp {
					port, cs = docaflow.TCPSourcePort, ip+36
				}
				binary.BigEndian.PutUint16(frame[cs:], checksum)
				before := bytes.Clone(frame)
				got, err := docaflow.Apply(frame, []docaflow.Action{
					{Operation: docaflow.Set, Field: docaflow.IPv4Source, Length: 32, Value: 0xcb00710a},
					{Operation: docaflow.Set, Field: docaflow.IPv4Destination, Length: 32, Value: 0xcb007114},
					{Operation: docaflow.Set, Field: port, Length: 16, Value: 20003},
					{Operation: docaflow.Set, Field: port + 1, Length: 16, Value: 20004},
				})
				if err != nil {
					t.Fatal(err)
				}
				if binary.BigEndian.Uint32(got[ip+12:]) != 0xcb00710a || binary.BigEndian.Uint32(got[ip+16:]) != 0xcb007114 || binary.BigEndian.Uint16(got[ip+20:]) != 20003 || binary.BigEndian.Uint16(got[ip+22:]) != 20004 {
					t.Fatal("incorrect rewritten addresses or ports")
				}
				if fold(got[ip:ip+20]) != fold(frame[ip:ip+20]) || !bytes.Equal(frame, before) {
					t.Fatal("IPv4 residual or original packet changed")
				}
				if !tcp && checksum == 0 {
					if binary.BigEndian.Uint16(got[cs:]) != 0 {
						t.Fatal("disabled UDP checksum became enabled")
					}
				} else if fold(got[ip+12:]) != fold(frame[ip+12:]) {
					t.Fatalf("transport residual changed: TCP=%v tag=%v checksum=%x", tcp, tagged, checksum)
				}
			}
		}
	}
}

func TestUDPZeroIsEncodedAsFFFF(t *testing.T) {
	frame, ip := packet(false, false)
	// Replacing source port 1000 by 1001 subtracts one from checksum 1.
	binary.BigEndian.PutUint16(frame[ip+26:], 1)
	got, err := docaflow.Apply(frame, []docaflow.Action{{Operation: docaflow.Set, Field: docaflow.UDPSourcePort, Length: 16, Value: 1001}})
	if err != nil {
		t.Fatal(err)
	}
	if binary.BigEndian.Uint16(got[ip+26:]) != 0xffff {
		t.Fatal("computed UDP zero was not encoded as 0xffff")
	}
}

func TestTTLWrapAndBitEdits(t *testing.T) {
	for _, ttl := range []byte{0, 1, 64, 255} {
		frame, ip := packet(false, false)
		frame[ip+8] = ttl
		got, err := docaflow.Apply(frame, []docaflow.Action{{Operation: docaflow.Add, Field: docaflow.IPv4TTL, Length: 8, Value: 255}})
		if err != nil {
			t.Fatal(err)
		}
		if got[ip+8] != ttl-1 || fold(got[ip:ip+20]) != fold(frame[ip:ip+20]) {
			t.Fatalf("TTL %d did not wrap with its checksum residual intact", ttl)
		}
	}
	frame, _ := packet(false, false)
	got, err := docaflow.Apply(frame, []docaflow.Action{{Operation: docaflow.Set, Field: docaflow.SourceMACUpper, Offset: 8, Length: 8, Value: 0x1234}})
	if err != nil {
		t.Fatal(err)
	}
	expected := bytes.Clone(frame)
	expected[8] = 0x34
	if !bytes.Equal(got, expected) {
		t.Fatal("partial SET changed bits outside its mask")
	}
}

func TestEditorReadsOwnWrites(t *testing.T) {
	frame, _ := packet(false, false)
	editor := docaflow.New(frame)
	if _, err := editor.Edit(docaflow.Action{Operation: docaflow.Set, Field: docaflow.IPv4Source, Length: 32, Value: 0x01020304}); err != nil {
		t.Fatal(err)
	}
	for field, want := range map[docaflow.Field]uint32{docaflow.IPv4Source: 0x01020304, docaflow.IPv4Protocol: 17, docaflow.IPv4TotalLength: 48, docaflow.IPv4DSCP: 42, docaflow.IPv4ECN: 3} {
		got, err := editor.Read(field)
		if err != nil || got != want {
			t.Fatalf("read %s = %d, %v; want %d", field, got, err, want)
		}
	}
}

func TestRejectedTransactionsLeaveInputUntouched(t *testing.T) {
	for _, test := range []struct {
		name   string
		mutate func([]byte) []byte
	}{
		{"truncated Ethernet", func(f []byte) []byte { return f[:13] }},
		{"truncated IPv4", func(f []byte) []byte { return f[:30] }},
		{"IPv6", func(f []byte) []byte { f[12], f[13] = 0x86, 0xdd; return f }},
		{"options", func(f []byte) []byte { f[14] = 0x46; return f }},
		{"fragment", func(f []byte) []byte { f[20] = 0x20; return f }},
		{"total length", func(f []byte) []byte { f[16] = 0xff; return f }},
		{"UDP length", func(f []byte) []byte { f[39]++; return f }},
		{"protocol mismatch", func(f []byte) []byte { f[23] = 6; f[46] = 0x50; return f }},
	} {
		t.Run(test.name, func(t *testing.T) {
			frame, _ := packet(false, false)
			frame = test.mutate(frame)
			before := bytes.Clone(frame)
			got, err := docaflow.Apply(frame, []docaflow.Action{
				{Operation: docaflow.Set, Field: docaflow.SourceMACUpper, Length: 32, Value: 1},
				{Operation: docaflow.Set, Field: docaflow.UDPSourcePort, Length: 16, Value: 20003},
			})
			var diagnosticError *diagnostic.Error
			if !errors.Is(err, docaflow.ErrInvalidPacket) || !errors.As(err, &diagnosticError) || got != nil || !bytes.Equal(frame, before) {
				t.Fatalf("non-atomic rejection or missing diagnostic: %x, %v", got, err)
			}
		})
	}
}

func TestInvalidActions(t *testing.T) {
	for _, action := range []docaflow.Action{
		{Operation: docaflow.Set, Field: 255, Length: 8},
		{Operation: docaflow.Set, Field: docaflow.IPv4TTL, Length: 0},
		{Operation: docaflow.Set, Field: docaflow.IPv4TTL, Length: 9},
		{Operation: docaflow.Set, Field: docaflow.IPv4TTL, Offset: 255, Length: 2},
		{Operation: docaflow.Add, Field: docaflow.IPv4Source, Length: 32},
		{Operation: 255, Field: docaflow.IPv4TTL, Length: 8},
		{Operation: docaflow.Set, Field: docaflow.IPv4TotalLength, Length: 16},
	} {
		frame, _ := packet(false, false)
		if _, err := docaflow.Apply(frame, []docaflow.Action{action}); !errors.Is(err, docaflow.ErrInvalidAction) {
			t.Fatalf("action %+v: %v", action, err)
		}
	}
}

func TestDiagnostic(t *testing.T) {
	frame, _ := packet(false, false)
	_, err := docaflow.New(frame).Edit(docaflow.Action{Operation: docaflow.Set, Field: docaflow.IPv4TTL, Offset: 4, Length: 8})
	want := "Packet edit is invalid\n  field: IPv4 TTL\n  condition: bit range\n  expected: 1..8 bits within the field\n  actual: offset 4, length 8\n  system error: unsupported packet edit"
	if err == nil || err.Error() != want {
		t.Fatalf("diagnostic = %v; want %s", err, want)
	}
}

func FuzzApply(f *testing.F) {
	for _, tcp := range []bool{false, true} {
		for _, tagged := range []bool{false, true} {
			frame, _ := packet(tcp, tagged)
			f.Add(frame, uint8(docaflow.IPv4TTL), uint8(0), uint8(8))
		}
	}
	f.Add([]byte{}, uint8(255), uint8(255), uint8(255))
	f.Fuzz(func(t *testing.T, frame []byte, field, offset, length uint8) {
		before := bytes.Clone(frame)
		got, err := docaflow.Apply(frame, []docaflow.Action{
			{Operation: docaflow.Set, Field: docaflow.SourceMACUpper, Length: 32, Value: 0x12345678},
			{Operation: docaflow.Set, Field: docaflow.Field(field), Offset: offset, Length: length, Value: 0xffffffff},
		})
		if !bytes.Equal(frame, before) {
			t.Fatal("borrowed input changed")
		}
		if err != nil {
			if got != nil || (!errors.Is(err, docaflow.ErrInvalidPacket) && !errors.Is(err, docaflow.ErrInvalidAction)) {
				t.Fatalf("partial result or unclassified error: %x, %v", got, err)
			}
			return
		}
		if len(got) != len(frame) {
			t.Fatal("nonstructural edits changed packet length")
		}
	})
}

func ExampleApply() {
	frame, _ := packet(false, false)
	result, err := docaflow.Apply(frame, []docaflow.Action{{Operation: docaflow.Add, Field: docaflow.IPv4TTL, Length: 8, Value: 255}})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(result[22], frame[22])
	// Output: 63 64
}

func packet(tcp, tagged bool) ([]byte, int) {
	ip := 14
	if tagged {
		ip = 18
	}
	f := make([]byte, ip+48)
	copy(f[:12], []byte{2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13})
	binary.BigEndian.PutUint16(f[12:], 0x800)
	if tagged {
		binary.BigEndian.PutUint16(f[12:], 0x8100)
		binary.BigEndian.PutUint16(f[16:], 0x800)
	}
	f[ip], f[ip+1], f[ip+8], f[ip+9] = 0x45, 0xab, 64, 17
	binary.BigEndian.PutUint16(f[ip+2:], 48)
	binary.BigEndian.PutUint16(f[ip+10:], 0x1234) // Intentionally nonzero checksum residual.
	copy(f[ip+12:ip+20], []byte{192, 0, 2, 1, 198, 51, 100, 2})
	binary.BigEndian.PutUint16(f[ip+20:], 1000)
	binary.BigEndian.PutUint16(f[ip+22:], 2000)
	binary.BigEndian.PutUint16(f[ip+24:], 28)
	binary.BigEndian.PutUint16(f[ip+26:], 0x5678)
	if tcp {
		f[ip+9], f[ip+32] = 6, 0x50
	}
	return f, ip
}

// Independent one's-complement residual oracle; do not call ChecksumDelta.
func fold(data []byte) uint16 {
	var sum uint32
	for len(data) >= 2 {
		sum += uint32(binary.BigEndian.Uint16(data))
		data = data[2:]
	}
	for sum>>16 != 0 {
		sum = sum&0xffff + sum>>16
	}
	return uint16(sum)
}

func TestHeaderTransactionOwnershipAndAbort(t *testing.T) {
	for _, tagged := range []bool{false, true} {
		for _, owned := range []bool{false, true} {
			frame, ip := packet(true, tagged)
			frame = append(frame, bytes.Repeat([]byte{0xa5}, 8192)...)
			before := bytes.Clone(frame)
			editor := docaflow.Begin(frame)
			for _, a := range []docaflow.Action{
				{Operation: docaflow.Set, Field: docaflow.SourceMACUpper, Length: 32, Value: 0x02123456},
				{Operation: docaflow.Add, Field: docaflow.IPv4TTL, Length: 8, Value: 255},
				{Operation: docaflow.Set, Field: docaflow.TCPSourcePort, Length: 16, Value: 12345},
			} {
				if _, err := editor.Edit(a); err != nil {
					t.Fatal(err)
				}
			}
			if !bytes.Equal(frame, before) {
				t.Fatal("uncommitted edit touched input")
			}
			ttl, err := editor.Read(docaflow.IPv4TTL)
			if err != nil {
				t.Fatal(err)
			}
			if ttl != 63 {
				t.Fatal("transaction did not read its own edits")
			}
			var got []byte
			if owned {
				got = editor.CommitOwned()
			} else {
				got = editor.Bytes()
			}
			if (&got[0] == &frame[0]) != owned || !bytes.Equal(got[64:], before[64:]) || fold(got[ip:ip+20]) != fold(before[ip:ip+20]) {
				t.Fatal("commit ownership, payload or checksum residual changed")
			}
			if !owned && !bytes.Equal(frame, before) {
				t.Fatal("borrowed commit changed original")
			}
		}
		frame, _ := packet(false, tagged)
		before := bytes.Clone(frame)
		editor := docaflow.Begin(frame)
		if _, err := editor.Edit(docaflow.Action{Operation: docaflow.Set, Field: docaflow.SourceMACUpper, Length: 32, Value: 0x02123456}); err != nil {
			t.Fatal(err)
		}
		if _, err := editor.Edit(docaflow.Action{Operation: docaflow.Set, Field: docaflow.TCPSourcePort, Length: 16, Value: 1}); !errors.Is(err, docaflow.ErrInvalidPacket) {
			t.Fatalf("protocol mismatch: %v", err)
		}
		if !bytes.Equal(frame, before) {
			t.Fatal("aborted transaction changed original")
		}
	}
}
