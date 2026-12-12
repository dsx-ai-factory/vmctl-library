// SPDX-License-Identifier: MIT
// Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
package main

import (
	"encoding/binary"
	"fmt"
	"strings"

	"github.com/NVIDIA/vmctl/internal/diagnostic"
	"github.com/NVIDIA/vmctl/pkg/device"
)

const ipmbAddress = 0x30
const dmiID = 20
const fruID = 18 // BlueField bf_fru inventory
var _ device.I2CResponder = (*inventoryIPMB)(nil)

type inventoryIPMB struct {
	areas          map[byte][]byte
	locators       [][]byte
	request, reply []byte
	dest           byte
	receiving      bool
}

func newInventoryIPMB(address, serial string) (*inventoryIPMB, error) {
	mac, err := parseMAC("pf0_mac", address)
	if err != nil {
		return nil, err
	}
	if err := validateSerial(serial); err != nil {
		return nil, err
	}
	// The Ethernet-only mlx5 model reserves 256 MACs and advertises no GUIDs.
	const identityTable = "Description:           UID                GuidsNumber\n" +
		"Base GUID:             0000000000000000        0\n" +
		"Base MAC:              %s            256\n"
	fru := textFRU(fmt.Sprintf(identityTable, strings.ReplaceAll(mac.String(), ":", "")))
	const cardIdentity = "Chassis Serial : %[1]s\n" +
		"Board Mfg : NVIDIA\nBoard Product : BlueField-3 DPU\nBoard Serial : %[1]s\n" +
		"Product Manufacturer : NVIDIA\nProduct Name : BlueField-3 DPU\nProduct Part Number : 900-9D3B6-00CV-AA0\nProduct Serial : %[1]s\n"
	dmi := textFRU(fmt.Sprintf(cardIdentity, serial))
	fruRecord, err := fruLocator(1, fruID, "bf_fru")
	if err != nil {
		return nil, err
	}
	dmiRecord, err := fruLocator(2, dmiID, "dmidecode_info")
	if err != nil {
		return nil, err
	}
	return &inventoryIPMB{
		areas:    map[byte][]byte{fruID: fru, dmiID: dmi},
		locators: [][]byte{fruRecord, dmiRecord},
	}, nil
}

// The BMC reads all advertised bytes over the shared IPMB channel. End the
// area at the text terminator so inventory reads don't fetch unused padding.
func textFRU(content string) []byte {
	return append([]byte(content), 0)
}

// The stock BMC reads these labels from the DPU's fw_info IPMB FRU.
func (p *inventoryIPMB) addFirmwareInfo(parameter func(string) (string, bool)) error {
	var info strings.Builder
	for _, field := range [][2]string{
		{"atf_version", "BlueField ATF version: "}, {"uefi_version", "BlueField UEFI version: "},
		{"bsp_version", "BlueField BSP version: "}, {"os_version", "OS Release Version: "},
		{"ofed_version", "BlueField OFED Version: "}, {"nic_version", "connectx_fw_ver: "},
		{"psid", "board_id: "}, {"node_guid", "node_guid: "}, {"system_image_guid", "sys_image_guid: "},
	} {
		v, ok := parameter(field[0])
		if !ok || v == "" {
			continue
		}
		if strings.IndexFunc(v, func(r rune) bool { return r < 32 || r > 126 }) >= 0 {
			return fmt.Errorf("invalid non-printable character in %s", field[0])
		}
		fmt.Fprintf(&info, "%s%s\n", field[1], v)
	}
	if info.Len() == 0 {
		return nil
	}
	const maxTextSize = 2000
	if info.Len() > maxTextSize {
		return fmt.Errorf("fw_info exceeds %d bytes", maxTextSize)
	}
	locator, err := fruLocator(3, 1, "fw_info")
	if err != nil {
		return err
	}
	p.areas[1] = textFRU(info.String())
	p.locators = append(p.locators, locator)
	return nil
}

// BlueField's set_emu_param.sh exports network inventory as an ifconfig/ip-link report in a
// 3200-byte area. This device serves the same text in an area sized to it.
func (p *inventoryIPMB) addNetworkInterface(parameter string, id byte, locatorName, interfaceName, address string) error {
	mac, err := parseMAC(parameter, address)
	if err != nil {
		return err
	}
	record := byte(len(p.locators) + 1)
	locator, err := fruLocator(record, id, locatorName)
	if err != nil {
		return err
	}
	const report = "LAN Interface:\n%[2]s: flags=4163<UP,BROADCAST,RUNNING,MULTICAST>  mtu 1500\n        ether %[1]s  txqueuelen 1000  (Ethernet)\n%[2]s: <BROADCAST,MULTICAST,UP,LOWER_UP> mtu 1500 state UP\n    link/ether %[1]s brd ff:ff:ff:ff:ff:ff\n"
	rendered := fmt.Sprintf(report, mac.String(), interfaceName)
	if id == 13 || id == 14 {
		rendered += "\tSpeed: 1000Mb/s\n"
	}
	// The stock BMC reads an area in 25-byte requests and does not retry one
	// that fails, so the area ends with its text: one request block past it,
	// which also terminates the text.
	area := make([]byte, (len(rendered)/25+1)*25)
	copy(area, rendered)
	p.areas[id] = area
	p.locators = append(p.locators, locator)
	return nil
}

func fruLocator(record, id byte, name string) ([]byte, error) {
	length := len(name)
	if length > 63 {
		return nil, &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "FRU locator name is too long", Fields: []diagnostic.Field{{Label: "length", Value: fmt.Sprint(length)}, {Label: "maximum length", Value: "63 bytes"}}}
	}
	size := byte(length)
	locator := []byte{record, 0, 0x51, 0x11, 11 + size, ipmbAddress << 1, id, 0x80, 0, 0, 0x10, 0, 1, 3, 0, 0xc0 | size}
	return append(locator, name...), nil
}

func (p *inventoryIPMB) Start(read bool) bool {
	// A busy frontend may have skipped the previous transaction's reply callback.
	p.reply, p.dest = nil, 0
	p.request = p.request[:0]
	p.receiving = !read
	return !read
}
func (p *inventoryIPMB) Write(v byte) bool {
	if !p.receiving || len(p.request) >= 255 {
		p.receiving = false
		return false
	}
	p.request = append(p.request, v)
	return true
}
func (*inventoryIPMB) Read() byte { return 0xff }
func (*inventoryIPMB) NACK()      {}
func validSum(b []byte, initial byte) bool {
	for _, v := range b {
		initial += v
	}
	return initial == 0
}
func (p *inventoryIPMB) Stop() {
	r := p.request
	if !p.receiving {
		return
	}
	p.receiving = false
	// The stock BMC uses requester 0x20 (wire byte 0x40). All responder LUNs share one inventory.
	if len(r) < 6 || r[0]&4 != 0 || r[2] != 0x40 || !validSum(r[:2], ipmbAddress<<1) || !validSum(r[2:], 0) {
		return
	}
	cc, data := p.command(r[0]>>2, r[4], r[5:len(r)-1])
	header := checksum([]byte{r[2], (r[0] & 0xfc) + 4 | r[3]&3})
	body := []byte{ipmbAddress << 1, r[3]&0xfc | r[0]&3, r[4], cc}
	body = append(body, data...)
	p.dest = r[2] >> 1
	p.reply = append(header[1:], checksum(body)...)
}
func (p *inventoryIPMB) I2CReply() (byte, []byte) {
	data := p.reply
	p.reply = nil
	return p.dest, data
}
func (p *inventoryIPMB) command(netfn, cmd byte, d []byte) (byte, []byte) {
	switch {
	case netfn == 6 && cmd == 1: // Get Device ID
		return 0, []byte{1, 0x80, 1, 0, 0x51, 0x0b, 0x19, 0x81, 0, 0, 0}
	case netfn == 0x0a && cmd == 0x20: // Get SDR Repository Info
		return 0, []byte{0x51, byte(len(p.locators)), 0, 0xff, 0xff, 0, 0, 0, 0, 0, 0, 0, 0, 2}
	case netfn == 4 && cmd == 0x20: // Get Device SDR Info
		// Preserve the DANTE firmware-trial response for every count selector.
		return 0, []byte{byte(len(p.locators)), 1}
	case (netfn == 4 || netfn == 0x0a) && cmd == 0x22:
		return 0, []byte{1, 0}
	case netfn == 0x0a && cmd == 0x23 || netfn == 4 && cmd == 0x21:
		if len(d) != 6 {
			return 0xc7, nil
		}
		record := binary.LittleEndian.Uint16(d[2:4])
		if record == 0 {
			record = 1
		}
		if int(record) > len(p.locators) {
			return 0xcb, nil
		}
		locator := p.locators[record-1]
		next := []byte{0xff, 0xff}
		if int(record) < len(p.locators) {
			next = binary.LittleEndian.AppendUint16(nil, record+1)
		}
		start := int(d[4])
		if start >= len(locator) {
			return 0xc9, nil
		}
		end := min(start+int(d[5]), len(locator))
		return 0, append(next, locator[start:end]...)
	case netfn == 0x0a && cmd == 0x10:
		if len(d) != 1 {
			return 0xc7, nil
		}
		area, ok := p.areas[d[0]]
		if !ok {
			return 0xcb, nil
		}
		return 0, []byte{byte(len(area) & 0xff), byte((len(area) >> 8) & 0xff), 0}
	case netfn == 0x0a && cmd == 0x11:
		if len(d) != 4 {
			return 0xc7, nil
		}
		area, ok := p.areas[d[0]]
		if !ok {
			return 0xcb, nil
		}
		start := int(binary.LittleEndian.Uint16(d[1:3]))
		if start >= len(area) {
			return 0xc9, nil
		}
		// The 255-byte native reply includes seven IPMB bytes and one count byte.
		end := min(start+int(d[3]), len(area), start+247)
		count := end - start
		if count < 0 || count > 247 {
			return 0xc9, nil
		}
		return 0, append([]byte{byte(count)}, area[start:end]...)
	}
	return 0xc1, nil
}

// Reset discards transaction and reply state, preserving configured inventory.
func (p *inventoryIPMB) Reset() {
	p.request, p.reply = nil, nil
	p.dest, p.receiving = 0, false
}
