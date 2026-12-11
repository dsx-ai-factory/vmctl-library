// SPDX-License-Identifier: MIT
// Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.

package main

import (
	"bytes"
	"fmt"
	"log"
	"net"
	"os"

	"github.com/NVIDIA/vmctl/internal/diagnostic"
	"github.com/NVIDIA/vmctl/pkg/device"
	"github.com/NVIDIA/vmctl/pkg/device/native"
)

const capacity = 16 * 1024

// area encodes an English-language FRU board or product area.
func area(prefix []byte, fields ...string) ([]byte, error) {
	for _, s := range fields {
		length := len(s)
		if length == 1 || length > 63 {
			return nil, &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "FRU text field length is invalid", Fields: []diagnostic.Field{{Label: "length", Value: fmt.Sprint(length)}, {Label: "expected length", Value: "0 or 2–63 bytes"}}}
		}
		prefix = append(prefix, 0xc0|byte(length))
		prefix = append(prefix, s...)
	}
	prefix = append(prefix, 0xc1)
	for len(prefix)%8 != 7 {
		prefix = append(prefix, 0)
	}
	blocks := (len(prefix) + 1) / 8
	if blocks > 255 {
		return nil, &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "FRU area is too large", Fields: []diagnostic.Field{{Label: "8-byte blocks", Value: fmt.Sprint(blocks)}, {Label: "maximum blocks", Value: "255"}}}
	}
	prefix[1] = byte(blocks)
	return checksum(prefix), nil
}

func checksum(data []byte) []byte {
	var sum byte
	for _, b := range data {
		sum += b
	}
	return append(data, -sum)
}

type eeprom struct {
	data         []byte
	cursor       uint16
	high         byte
	addressBytes int
}

func validateSerial(serial string) error {
	// A one-byte text field would encode as 0xc1, the end-of-fields marker.
	if len(serial) < 2 || len(serial) > 63 {
		return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "BlueField FRU serial number is invalid", Fields: []diagnostic.Field{{Label: "parameter", Value: "serial_number"}, {Label: "length", Value: fmt.Sprint(len(serial))}, {Label: "expected length", Value: "2–63 printable ASCII characters"}}}
	}
	for _, c := range serial {
		if c < 32 || c > 126 {
			return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "BlueField FRU serial number is invalid", Fields: []diagnostic.Field{{Label: "parameter", Value: "serial_number"}, {Label: "expected characters", Value: "printable ASCII"}}}
		}
	}
	return nil
}

func newEEPROM(serial string) (*eeprom, error) {
	if err := validateSerial(serial); err != nil {
		return nil, err
	}
	// Fixed lab manufacturing date: 2026-10-03 UTC, in minutes since 1996-01-01.
	board, err := area([]byte{1, 0, 0, 0xa0, 0xd1, 0xf6}, "Nvidia", "BlueField-3 DPU", serial, "LAB-BF3-BMC", "")
	if err != nil {
		return nil, err
	}
	product, err := area([]byte{1, 0, 0}, "NVIDIA", "BlueField-3 DPU", "LAB-BF3", "01", serial, "", "")
	if err != nil {
		return nil, err
	}
	// Keep both inventory areas above the bootloader management MAC slot.
	const boardStart = 0x100
	productBlock := (boardStart + len(board)) / 8
	if productBlock > 255 {
		return nil, &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "FRU product area offset is too large", Fields: []diagnostic.Field{{Label: "8-byte block", Value: fmt.Sprint(productBlock)}, {Label: "maximum block", Value: "255"}}}
	}
	data := bytes.Repeat([]byte{0xff}, capacity)
	header := checksum([]byte{1, 0, 0, boardStart / 8, byte(productBlock), 0, 0})
	copy(data, header)
	copy(data[boardStart:], board)
	copy(data[productBlock*8:], product)
	return &eeprom{data: data}, nil
}

// The BF-26.04-8 bootloader reads its management MAC at EEPROM offset 0x79.
func (e *eeprom) setManagementMAC(text string) error {
	mac, err := parseMAC("management_mac", text)
	if err != nil {
		return err
	}
	copy(e.data[0x79:], mac)
	return nil
}

func (e *eeprom) Start(read bool) bool {
	if !read {
		e.addressBytes = 0
	}
	return true
}

func (e *eeprom) Write(b byte) bool {
	switch e.addressBytes {
	case 0:
		e.high = b
	case 1:
		e.cursor = (uint16(e.high)<<8 | uint16(b)) % capacity
	default:
		return false // Inventory is read-only.
	}
	e.addressBytes++
	return true
}

func (e *eeprom) Read() byte {
	b := e.data[e.cursor]
	e.cursor = (e.cursor + 1) % capacity
	return b
}
func (*eeprom) NACK() {}
func (*eeprom) Stop() {}

// Reset clears the transaction cursor while preserving read-only inventory.
func (e *eeprom) Reset() { e.cursor, e.high, e.addressBytes = 0, 0, 0 }

func parseMAC(parameter, text string) (net.HardwareAddr, error) {
	mac, err := net.ParseMAC(text)
	if err != nil || len(mac) != 6 || mac[0]&1 != 0 || bytes.Equal(mac, make([]byte, 6)) {
		return nil, &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "BlueField FRU MAC address is invalid", Fields: []diagnostic.Field{{Label: "parameter", Value: parameter}, {Label: "value", Value: text}, {Label: "expected address", Value: "nonzero unicast 6-byte MAC"}}, Cause: err}
	}
	return mac, nil
}

func setup(s *native.Setup) error {
	serial, set := s.Parameter("serial_number")
	if !set {
		serial = "VMCTL-FRU-01"
	}
	if s.Port() == "ipmb" {
		handler := &inventoryIPMB{}
		if err := s.OnAttach(func() error {
			mac, _ := s.Parameter("pf0_mac")
			inventory, err := newInventoryIPMB(mac, serial)
			if err == nil {
				err = inventory.addFirmwareInfo(s.Parameter)
			}
			for _, port := range []struct {
				parameter, locator, name string
				id                       byte
			}{
				{"port0_mac", "eth0", "p0", 13},
				{"port1_mac", "eth1", "p1", 14},
				{"oob_mac", "oob0", "oob_net0", 17},
			} {
				if address, set := s.Parameter(port.parameter); set && err == nil {
					err = inventory.addNetworkInterface(port.parameter, port.id, port.locator, port.name, address)
				}
			}
			if err == nil {
				*handler = *inventory
			}
			return err
		}); err != nil {
			return err
		}
		var target device.I2CHandler = handler
		reset := handler.Reset
		if enabled, _ := s.Parameter("probe_bmc_device_id"); enabled == "true" {
			probe := &deviceIDProbe{inventoryIPMB: handler}
			target, reset = probe, probe.Reset
		}
		if err := s.OnReset(reset); err != nil {
			return err
		}
		if err := s.I2CTarget(9, ipmbAddress, target); err != nil {
			return err
		}
		return s.Attach()
	}
	e, err := newEEPROM(serial)
	if err != nil {
		return err
	}
	if mac, set := s.Parameter("management_mac"); set {
		if err := e.setManagementMAC(mac); err != nil {
			return err
		}
	}
	if err := s.OnReset(e.Reset); err != nil {
		return err
	}
	if err := s.I2CTarget(2, 0x50, e); err != nil {
		return err
	}
	return s.Attach()
}

func init() {
	if err := native.RegisterSetup("bluefield-fru", []string{"fru", "ipmb"}, setup); err != nil {
		log.Fatal(err)
	}
}
func main() {
	if err := native.WriteDescriptor(os.Stdout); err != nil {
		log.Fatal(err)
	}
}
