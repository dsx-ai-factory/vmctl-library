// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strings"
	"testing"

	"github.com/NVIDIA/vmctl/internal/diagnostic"
)

func TestEEPROMReadOnlyRepeatedStartAndWrap(t *testing.T) {
	e, err := newEEPROM("VMCTL-FRU-01")
	if err != nil {
		t.Fatal(err)
	}
	if !e.Start(false) || !e.Write(0x3f) || !e.Write(0xff) || !e.Start(true) {
		t.Fatal("offset selection failed")
	}
	if e.Read() != 0xff || e.Read() != 1 {
		t.Fatal("read did not wrap into FRU header")
	}
	e.Stop()
	if !e.Start(false) || !e.Write(0) || !e.Write(0) || e.Write(0xff) {
		t.Fatal("EEPROM accepted an inventory write")
	}
	if !e.Start(true) || e.Read() != 1 {
		t.Fatal("repeated START changed inventory")
	}
	e.Reset()
	if e.cursor != 0 || e.high != 0 || e.addressBytes != 0 || e.Read() != 1 {
		t.Fatal("reset did not restore read state")
	}
}

func TestInventoryParameterValidation(t *testing.T) {
	for _, serial := range []string{"", "A", strings.Repeat("A", 64), "A\x00B", "Aé"} {
		if err := validateSerial(serial); !diagnostic.IsCode(err, diagnostic.CodeInvalidInput) {
			t.Fatalf("serial %q: %v", serial, err)
		}
	}
	for _, serial := range []string{"AB", strings.Repeat("A", 63)} {
		if _, err := newEEPROM(serial); err != nil {
			t.Fatal(err)
		}
	}
	want := "BlueField FRU serial number is invalid\n  parameter: serial_number\n  length: 1\n  expected length: 2–63 printable ASCII characters"
	if err := validateSerial("A"); err == nil || err.Error() != want {
		t.Fatalf("serial diagnostic = %v; want %s", err, want)
	}
	want = "BlueField FRU serial number is invalid\n  parameter: serial_number\n  expected characters: printable ASCII"
	if err := validateSerial("Aé"); err == nil || err.Error() != want {
		t.Fatalf("serial diagnostic = %v; want %s", err, want)
	}
	for _, mac := range []string{"", "bad", "00:00:00:00:00:00", "01:00:00:00:00:01", "02:00:00:00:00:00:00:01"} {
		if _, err := newInventoryIPMB(mac, "VMCTL-FRU-01"); !diagnostic.IsCode(err, diagnostic.CodeInvalidInput) {
			t.Fatalf("IPMB MAC %q: %v", mac, err)
		}
		e, err := newEEPROM("VMCTL-FRU-01")
		if err != nil {
			t.Fatal(err)
		}
		if err := e.setManagementMAC(mac); !diagnostic.IsCode(err, diagnostic.CodeInvalidInput) {
			t.Fatalf("management MAC %q: %v", mac, err)
		}
	}
	want = "BlueField FRU MAC address is invalid\n  parameter: pf0_mac\n  value: 01:00:00:00:00:01\n  expected address: nonzero unicast 6-byte MAC"
	if _, err := newInventoryIPMB("01:00:00:00:00:01", "VMCTL-FRU-01"); err == nil || err.Error() != want {
		t.Fatalf("MAC diagnostic = %v; want %s", err, want)
	}
}

func TestIPMBInvalidRequestsAndReset(t *testing.T) {
	p, err := newInventoryIPMB("02:00:00:02:00:02", "VMCTL-FRU-01")
	if err != nil {
		t.Fatal(err)
	}
	for _, frame := range [][]byte{{}, {0x28}, requestFrame(0x0b, 1), {0x28, 0x78, 0x40, 4, 0x10, 18, 0}} {
		if _, reply := transactIPMB(t, p, frame); len(reply) != 0 {
			t.Fatalf("invalid request produced %x", reply)
		}
	}
	if p.Start(true) || p.Write(1) {
		t.Fatal("IPMB target accepted an unsupported read")
	}
	p.Stop()
	// A valid maximum-size request must reply before testing its overflow.
	maximum := requestFrame(6, 1, make([]byte, 249)...)
	if _, reply := transactIPMB(t, p, maximum); len(reply) != 18 || reply[5] != 0 {
		t.Fatalf("maximum-size request reply = %x; want successful Device ID", reply)
	}
	if !p.Start(false) {
		t.Fatal("START rejected")
	}
	for _, b := range maximum {
		if !p.Write(b) {
			t.Fatal("request rejected before limit")
		}
	}
	if p.Write(0) {
		t.Fatal("oversized request accepted")
	}
	p.Stop()
	if _, reply := p.I2CReply(); len(reply) != 0 {
		t.Fatal("oversized request produced a reply")
	}
	frame := requestFrame(0x0a, 0x10, fruID)
	if !p.Start(false) {
		t.Fatal("START rejected")
	}
	for _, b := range frame {
		if !p.Write(b) {
			t.Fatal("write rejected")
		}
	}
	p.Stop()
	p.Reset()
	if _, reply := p.I2CReply(); len(reply) != 0 {
		t.Fatal("reply survived reset")
	}
	for _, tc := range []struct {
		id   byte
		size uint16
	}{{fruID, 1280}, {dmiID, 1310}} {
		_, reply := transactIPMB(t, p, requestFrame(0x0a, 0x10, tc.id))
		if len(reply) != 10 || reply[5] != 0 || binary.LittleEndian.Uint16(reply[6:8]) != tc.size || reply[8] != 0 {
			t.Fatalf("FRU %d inventory after reset = %x; want success and size %d", tc.id, reply, tc.size)
		}
	}
}

func TestIPMBCompletionCodes(t *testing.T) {
	p, err := newInventoryIPMB("02:00:00:02:00:02", "VMCTL-FRU-01")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name           string
		netfn, command byte
		data           []byte
		code           byte
	}{
		{"unknown command", 0, 0, nil, 0xc1},
		{"short area info", 10, 0x10, nil, 0xc7},
		{"unknown area info", 10, 0x10, []byte{19}, 0xcb},
		{"short read", 10, 0x11, []byte{fruID}, 0xc7},
		{"unknown read area", 10, 0x11, []byte{19, 0, 0, 1}, 0xcb},
		{"read past end", 10, 0x11, []byte{fruID, 0, 5, 1}, 0xc9},
		{"short SDR", 10, 0x23, nil, 0xc7},
		{"unknown SDR", 10, 0x23, []byte{0, 0, 3, 0, 0, 1}, 0xcb},
		{"SDR offset", 10, 0x23, []byte{0, 0, 1, 0, 255, 1}, 0xc9},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dest, reply := transactIPMB(t, p, requestFrame(tc.netfn, tc.command, tc.data...))
			if dest != 0x20 || len(reply) != 7 || reply[5] != tc.code {
				t.Fatalf("reply = %x; expected completion %#x", reply, tc.code)
			}
		})
	}
	// A zero-count FRU read and a read clipped at EOF are both valid.
	for _, tc := range []struct {
		offset      uint16
		count, want byte
	}{{0, 0, 0}, {1279, 25, 1}} {
		code, data := p.command(10, 0x11, []byte{fruID, byte(tc.offset & 255), byte(tc.offset >> 8), tc.count})
		if code != 0 || len(data) != int(tc.want)+1 || data[0] != tc.want {
			t.Fatalf("clipped read = %#x %x", code, data)
		}
	}
}

func TestFRUEncodingBounds(t *testing.T) {
	for _, length := range []int{1, 64} {
		_, err := area([]byte{1, 0, 0}, strings.Repeat("A", length))
		if !diagnostic.IsCode(err, diagnostic.CodeInvalidInput) {
			t.Fatalf("field length %d: %v", length, err)
		}
	}
	fields := make([]string, 40)
	for i := range fields {
		fields[i] = strings.Repeat("A", 63)
	}
	want := "FRU area is too large\n  8-byte blocks: 321\n  maximum blocks: 255"
	if _, err := area([]byte{1, 0, 0}, fields...); err == nil || err.Error() != want {
		t.Fatalf("area diagnostic = %v; want %s", err, want)
	}
	want = "FRU locator name is too long\n  length: 64\n  maximum length: 63 bytes"
	if _, err := fruLocator(1, fruID, strings.Repeat("A", 64)); err == nil || err.Error() != want {
		t.Fatalf("locator diagnostic = %v; want %s", err, want)
	}
	e, err := newEEPROM("VMCTL-FRU-01")
	if err != nil {
		t.Fatal(err)
	}
	original := bytes.Clone(e.data)
	e.Reset()
	if !bytes.Equal(e.data, original) {
		t.Fatal("reset changed inventory bytes")
	}
}

func TestIPMBDiscardsUncollectedReplyOnStart(t *testing.T) {
	p, err := newInventoryIPMB("02:00:00:02:00:02", "VMCTL-FRU-01")
	if err != nil {
		t.Fatal(err)
	}
	request := requestFrame(0x0a, 0x10, fruID)
	if !p.Start(false) {
		t.Fatal("START rejected")
	}
	for _, b := range request {
		if !p.Write(b) {
			t.Fatal("request byte rejected")
		}
	}
	p.Stop()
	// A busy frontend skips the reply callback after this STOP.
	request[len(request)-1]++
	if _, reply := transactIPMB(t, p, request); len(reply) != 0 {
		t.Fatalf("request with invalid checksum returned stale reply %x", reply)
	}
}

func TestDeviceSDRInfoCounts(t *testing.T) {
	p, err := newInventoryIPMB("02:00:00:02:00:02", "VMCTL-FRU-01")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		data  []byte
		count byte
	}{
		{"default sensor count", nil, 0},
		{"explicit sensor count", []byte{0}, 0},
		{"SDR count", []byte{1}, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dest, reply := transactIPMB(t, p, requestFrame(4, 0x20, tc.data...))
			if dest != 0x20 || len(reply) != 9 || reply[5] != 0 || reply[6] != tc.count || reply[7] != 0 {
				t.Fatalf("SDR info reply = %x; want count %d and no sensor flags", reply, tc.count)
			}
			if !validSum(reply[:2], dest<<1) || !validSum(reply[2:], 0) {
				t.Fatal("reply checksum is invalid")
			}
		})
	}
}

func TestSDRRecordSelectors(t *testing.T) {
	p, err := newInventoryIPMB("02:00:00:02:00:02", "VMCTL-FRU-01")
	if err != nil {
		t.Fatal(err)
	}
	for _, command := range []struct {
		name       string
		netfn, cmd byte
	}{
		{"storage", 0x0a, 0x23},
		{"device", 4, 0x21},
	} {
		for _, record := range []uint16{0, 1, 2, 3, 0xffff} {
			t.Run(fmt.Sprintf("%s/%04x", command.name, record), func(t *testing.T) {
				request := []byte{0, 0, byte(record & 0xff), byte(record >> 8), 0, 255}
				dest, reply := transactIPMB(t, p, requestFrame(command.netfn, command.cmd, request...))
				var want []byte
				switch {
				case record == 0 || record == 1:
					want = append([]byte{0, 2, 0}, p.locators[0]...)
				case record == 2 || record == 0xffff && command.netfn == 0x0a:
					want = append([]byte{0, 0xff, 0xff}, p.locators[1]...)
				default:
					want = []byte{0xcb}
				}
				if dest != 0x20 || len(reply) != 6+len(want) || !bytes.Equal(reply[5:len(reply)-1], want) {
					t.Fatalf("SDR reply = %x; want completion and data %x", reply, want)
				}
				if !validSum(reply[:2], dest<<1) || !validSum(reply[2:], 0) {
					t.Fatal("reply checksum is invalid")
				}
			})
		}
	}
}
