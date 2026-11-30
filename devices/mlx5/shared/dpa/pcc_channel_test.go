// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import (
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dma"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/queue"
	"testing"
)

// Public command-channel component transport: posted receive descriptors,
// production SEND/RECV consumers and owner-last CQ publication in both directions.
// Context offsets follow the pinned public host builder's 168-byte copy.
type pccChannel struct {
	hostPosted         uint16
	memory             *Space
	host               *Space
	receive            queue.ReceiveQueue
	send               queue.SendQueue
	cq, replies, armed uint32
}

func newPCCChannel(t *testing.T, memory *Space) *pccChannel {
	t.Helper()
	c := &pccChannel{memory: memory, host: space(t, 8192, 1), hostPosted: 4}
	if err := c.host.Map(0, 8192, Readable|Writable, nil); err != nil {
		t.Fatal(err)
	}
	data := make([]byte, 16384)
	for off, v := range map[int]uint32{8: 9, 12: 2, 44: 1, 0x34: 9, 0x58: 22, 0x5c: 3, 0x6c: 2, 0xa0: 23} {
		binary.LittleEndian.PutUint32(data[off:], v)
	}
	for off, v := range map[int]uint64{16: 0x98000100, 24: 0x98000200, 32: 0x98000100, 0x70: 0x98000208, 0x78: 0x98000400, 0x80: 0x98000300, 0x88: 0x98002000} {
		binary.LittleEndian.PutUint64(data[off:], v)
	}
	for i := 0; i < 4; i++ {
		data[0x100+i*64+63] = 0xf1
		off := 0x300 + i*16
		binary.BigEndian.PutUint32(data[off:], 512)
		binary.BigEndian.PutUint32(data[off+4:], 4)
		binary.BigEndian.PutUint64(data[off+8:], 0x98001000+uint64(i)*512)
	}
	binary.BigEndian.PutUint32(data[0x208:], 4)
	if err := memory.Map(0x98000000, uint64(len(data)), Readable|Writable, data); err != nil {
		t.Fatal(err)
	}
	c.receive = queue.ReceiveQueue{PD: 1, Ring: dma.Ring{Pages: []uint64{0x98000000}, PageShift: 12, BaseOffset: 0x300, LogSize: 2, LogStride: 4}}
	c.receive.CheckKey = func(key, pd uint32, address, length uint64) error {
		if key != 4 || pd != 1 || address < 0x98001000 || address > 0x98001800 || length > 0x98001800-address {
			return ErrPermission
		}
		return nil
	}
	c.receive.WriteKey = func(key, pd uint32, address uint64, payload []byte) error { return memory.Write(address, payload) }
	c.receive.Complete = func(counter uint16, length uint32) error {
		var entry [64]byte
		binary.BigEndian.PutUint32(entry[44:], length)
		binary.BigEndian.PutUint32(entry[56:], 22)
		binary.BigEndian.PutUint16(entry[60:], counter)
		entry[63] = 0x20
		if err := queue.Publish(memory, dma.Ring{Pages: []uint64{0x98000000}, PageShift: 12, BaseOffset: 0x100, LogSize: 2, LogStride: 6}, c.cq, entry[:]); err != nil {
			return err
		}
		c.cq++
		return nil
	}
	c.send = queue.SendQueue{QPN: 22, PD: 1, Ring: dma.Ring{Pages: []uint64{0x98000000}, PageShift: 12, BaseOffset: 0x400, LogSize: 2, LogStride: 6}}
	c.send.Complete = func(counter uint16, opcode byte) error {
		var entry [64]byte
		binary.BigEndian.PutUint32(entry[56:], uint32(opcode)<<24|22)
		binary.BigEndian.PutUint16(entry[60:], counter)
		if err := queue.Publish(memory, dma.Ring{Pages: []uint64{0x98000000}, PageShift: 12, BaseOffset: 0x100, LogSize: 2, LogStride: 6}, c.cq, entry[:]); err != nil {
			return err
		}
		c.cq++
		return nil
	}
	c.send.ReadKey = func(memory dma.Memory, key, pd uint32, address uint64, dst []byte) error {
		if key != 3 || pd != 1 || address < 0x98002000 || address > 0x98002800 || uint64(len(dst)) > 0x98002800-address {
			return ErrPermission
		}
		return memory.Read(address, dst)
	}
	// Posted host receive slots for the actual vendor replies.
	descriptors := make([]byte, 64)
	for i := 0; i < 4; i++ {
		binary.BigEndian.PutUint32(descriptors[i*16:], 512)
		binary.BigEndian.PutUint32(descriptors[i*16+4:], 5)
		binary.BigEndian.PutUint64(descriptors[i*16+8:], uint64(i)*512)
	}
	if err := c.host.Write(4096, descriptors); err != nil {
		t.Fatal(err)
	}
	receive := &queue.ReceiveQueue{PD: 1, Ring: dma.Ring{Pages: []uint64{4096}, PageShift: 12, LogSize: 2, LogStride: 4}}
	receive.CheckKey = func(key, pd uint32, address, length uint64) error {
		if key != 5 || pd != 1 || address > 2048 || length > 2048-address {
			return ErrPermission
		}
		return nil
	}
	receive.WriteKey = func(key, pd uint32, address uint64, payload []byte) error { return c.host.Write(address, payload) }
	receive.Complete = func(counter uint16, length uint32) error { c.replies++; return nil }
	c.send.Deliver = func(payload []byte) error { return receive.Deliver(c.host, c.hostPosted, payload) }
	return c
}
