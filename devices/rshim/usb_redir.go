// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package main

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"

	"github.com/NVIDIA/vmctl/devices/rshim/model"
)

// startUSB exposes the boot-channel subset of usbredir to one QEMU client at a time.
func startUSB(ctx context.Context, b *model.Board) (func(), error) {
	dir, err := os.MkdirTemp("", "vmctl-rshim-usb-")
	if err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "device.sock")
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		os.Remove(dir)
		return nil, err
	}
	log.Printf("RShim USB socket: %s", path)
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer os.Remove(dir)
		stop := context.AfterFunc(ctx, func() { listener.Close() })
		defer stop()
		for {
			c, err := listener.AcceptUnix()
			if err != nil {
				return
			}
			closeConn := context.AfterFunc(ctx, func() { c.Close() })
			err = serveUSB(c, b)
			closeConn()
			c.Close()
			if err != nil && ctx.Err() == nil && !errors.Is(err, io.EOF) {
				log.Printf("RShim USB: %v", err)
			}
		}
	}()
	return func() { cancel(); <-done }, nil
}

var le = binary.LittleEndian

func usbReply(w io.Writer, kind, id uint32, payload []byte) error {
	hdr := make([]byte, 12)
	le.PutUint32(hdr, kind)
	le.PutUint32(hdr[4:], uint32(len(payload)))
	le.PutUint32(hdr[8:], id)
	if _, err := w.Write(hdr); err != nil {
		return err
	}
	_, err := w.Write(payload)
	return err
}

var usbDevice = []byte{18, 1, 0, 2, 0, 0, 0, 64, 0xdc, 0x22, 0x1c, 2, 1, 0, 0, 0, 0, 1}
var usbConfig = []byte{
	9, 2, 55, 0, 2, 1, 0, 128, 50,
	9, 4, 0, 0, 1, 255, 0, 0, 0, 7, 5, 1, 2, 0, 2, 0,
	9, 4, 1, 0, 3, 255, 1, 0, 0, 7, 5, 2, 2, 0, 2, 0, 7, 5, 0x82, 2, 0, 2, 0, 7, 5, 0x83, 3, 8, 0, 8,
}

func usbHello(w io.Writer) error {
	hello := make([]byte, 68)
	copy(hello, "vmctl RShim")
	le.PutUint32(hello[64:], 18)
	if err := usbReply(w, 0, 0, hello); err != nil {
		return err
	}
	ifaces := make([]byte, 132)
	le.PutUint32(ifaces, 2)
	ifaces[5] = 1
	ifaces[36] = 255
	ifaces[37] = 255
	ifaces[69] = 1
	if err := usbReply(w, 4, 0, ifaces); err != nil {
		return err
	}
	eps := make([]byte, 160)
	for i := range 32 {
		eps[i] = 255
	}
	for _, e := range []struct{ index, kind, iface, interval, size int }{{0, 0, 0, 0, 64}, {16, 0, 0, 0, 64}, {1, 2, 0, 0, 512}, {2, 2, 1, 0, 512}, {18, 2, 1, 0, 512}, {19, 3, 1, 8, 8}} {
		eps[e.index] = byte(e.kind)
		eps[32+e.index] = byte(e.interval)
		eps[64+e.index] = byte(e.iface)
		le.PutUint16(eps[96+2*e.index:], uint16(e.size))
	}
	if err := usbReply(w, 5, 0, eps); err != nil {
		return err
	}
	return usbReply(w, 1, 0, []byte{2, 0, 0, 0, 0xdc, 0x22, 0x1c, 2, 1, 0})
}

func usbControl(b *model.Board, p []byte) ([]byte, error) {
	if len(p) < 10 {
		return nil, io.ErrUnexpectedEOF
	}
	reply := append([]byte(nil), p[:10]...)
	reply[3] = 4
	le.PutUint16(reply[8:], 0)
	value, index, size := le.Uint16(p[4:]), le.Uint16(p[6:]), le.Uint16(p[8:])
	if p[2] == 0x80 && p[1] == 6 {
		var desc []byte
		switch value >> 8 {
		case 1:
			desc = usbDevice
		case 2:
			desc = usbConfig
		default:
			return reply, nil
		}
		desc = desc[:min(len(desc), int(size))]
		reply[3] = 0
		le.PutUint16(reply[8:], uint16(len(desc)))
		return append(reply, desc...), nil
	}
	if p[1] != 0 || (size != 4 && size != 8) {
		return reply, nil
	}
	var base uint64
	switch value {
	case 0x1300:
	case 0x1304:
		base = model.WatchdogControl
	case 0x1340:
		base = 0x400000
	default:
		return reply, nil
	}
	addr := base + uint64(index)
	switch p[2] {
	case 0xc2:
		v, err := b.Read(addr, uint32(size))
		if err != nil {
			return reply, nil
		}
		// BF3 USB computes free words as 1024 minus occupancy. The model's
		// legacy FIFO has 512 slots; reserve the difference on this interface.
		if addr == model.BootFIFOCount {
			v += 1024 - model.BootWords
		}
		var data [8]byte
		le.PutUint64(data[:], v)
		reply = append(reply, data[:size]...)
	case 0x42:
		if len(p) != 10+int(size) {
			return reply, nil
		}
		var data [8]byte
		copy(data[:], p[10:])
		if err := b.Write(addr, le.Uint64(data[:]), uint32(size)); err != nil {
			return reply, nil
		}
	default:
		return reply, nil
	}
	reply[3] = 0
	le.PutUint16(reply[8:], size)
	return reply, nil
}

func usbBulk(b *model.Board, p []byte) ([]byte, error) {
	if len(p) < 8 {
		return nil, io.ErrUnexpectedEOF
	}
	reply := append([]byte(nil), p[:8]...)
	reply[1] = 4
	le.PutUint16(reply[2:], 0)
	n := int(le.Uint16(p[2:]))
	if n != len(p)-8 || n%8 != 0 {
		return reply, nil
	}
	var addr uint64
	switch p[0] {
	case 1:
		addr = model.BootFIFOData
	case 2:
		addr = model.HostToTileData
	default:
		return reply, nil
	}
	for off := 0; off < n; off += 8 {
		if err := b.Write(addr, le.Uint64(p[8+off:]), 8); err != nil {
			return reply, nil
		}
		le.PutUint16(reply[2:], uint16(off+8))
	}
	reply[1] = 0
	return reply, nil
}

func serveUSB(conn io.ReadWriter, b *model.Board) error {
	var hdr [12]byte
	for {
		if _, err := io.ReadFull(conn, hdr[:]); err != nil {
			return err
		}
		kind, n, id := le.Uint32(hdr[:]), le.Uint32(hdr[4:]), le.Uint32(hdr[8:])
		if n > 1<<20 {
			return fmt.Errorf("USB packet exceeds 1 MiB: %d", n)
		}
		p := make([]byte, n)
		if _, err := io.ReadFull(conn, p); err != nil {
			return err
		}
		var reply []byte
		var err error
		switch kind {
		case 0:
			if err := usbHello(conn); err != nil {
				return err
			}
			continue
		case 6, 7:
			kind = 8
			reply = []byte{0, 1}
			if len(p) > 0 {
				reply[1] = p[0]
			}
		case 9, 10:
			kind = 11
			reply = []byte{0, 0, 0}
			if len(p) > 0 {
				reply[1] = p[0]
			}
		case 15:
			kind = 17
			reply = append([]byte{0}, p...)
		case 100:
			reply, err = usbControl(b, p)
		case 101:
			reply, err = usbBulk(b, p)
		default:
			continue
		}
		if err != nil {
			return err
		}
		if err := usbReply(conn, kind, id, reply); err != nil {
			return err
		}
	}
}
