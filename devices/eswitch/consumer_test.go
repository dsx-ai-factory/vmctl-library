// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package eswitch_test

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math/bits"
	"testing"

	"github.com/nvidia-dev/vmctl/devices/eswitch"
)

// A second device adapter needs only the library and guest DMA/packet services.
// Exercise the exported BAR and event API, without importing mlx5 or inserting
// rules into private engine maps. Commands use the common PRM wire interface.
func TestIndependentDeviceRuleLifecycle(t *testing.T) {
	first := newConsumer(t)
	second := newConsumer(t)
	for _, consumer := range []*consumerDevice{first, second} {
		consumer.initialize(t)
	}
	input := make([]byte, 64)
	input[16], input[27] = 4, 3 // FDB, eight entries.
	table := first.id(t, 0x930, input)
	input = make([]byte, 1024)
	input[16] = 4
	binary.BigEndian.PutUint32(input[20:], table)
	binary.BigEndian.PutUint32(input[36:], 7)
	group := first.id(t, 0x933, input) // Wildcard match.
	input = make([]byte, 64)
	input[16] = 4
	binary.BigEndian.PutUint32(input[20:], table)
	first.command(t, 0x92f, input, 16) // Bind the FDB root.
	counter := first.id(t, 0x939, make([]byte, 16))
	install := func(forward bool) {
		t.Helper()
		size := 840
		if forward {
			size = 848
		}
		in := make([]byte, size)
		in[16] = 4
		binary.BigEndian.PutUint32(in[20:], table)
		binary.BigEndian.PutUint32(in[68:], group)
		in[79], in[87] = 2|8, 1 // DROP + COUNT, one counter.
		counterAt := 832
		if forward {
			in[79], in[83] = 4|8, 1                      // FWD + COUNT, one destination.
			binary.BigEndian.PutUint32(in[832:], 0xffff) // Uplink.
			counterAt = 840
		}
		binary.BigEndian.PutUint32(in[counterAt:], counter)
		first.command(t, 0x936, in, 16)
	}
	remove := func() {
		t.Helper()
		in := make([]byte, 64)
		in[16] = 4
		binary.BigEndian.PutUint32(in[20:], table)
		first.command(t, 0x938, in, 16)
	}
	frame := make([]byte, 60)
	copy(frame, []byte{2, 0, 0, 0, 0, 1, 2, 0, 0, 0, 0, 2, 8, 6})
	install(true)
	first.receive(t, frame)
	second.receive(t, frame)
	if len(first.link.tx) != 1 || !bytes.Equal(first.link.tx[0], frame) || len(second.link.tx) != 0 {
		t.Fatal("forwarding or instance isolation failed")
	}
	remove()
	first.receive(t, frame)
	if len(first.link.tx) != 1 {
		t.Fatal("deleted rule still forwarded")
	}
	install(false)
	first.receive(t, frame)
	if len(first.link.tx) != 1 {
		t.Fatal("DROP forwarded a packet")
	}
	remove()
	install(true)
	first.receive(t, frame)
	if len(first.link.tx) != 2 {
		t.Fatal("recreated rule did not forward")
	}
	query := make([]byte, 32)
	binary.BigEndian.PutUint32(query[28:], counter)
	out := first.command(t, 0x93b, query, 32)
	if packets, octets := binary.BigEndian.Uint64(out[16:]), binary.BigEndian.Uint64(out[24:]); packets != 3 || octets != 180 {
		t.Fatalf("counter = %d packets / %d bytes; want forward + drop + forward", packets, octets)
	}
	first.engine.Reset()
	first.initialize(t)
	first.receive(t, frame)
	if len(first.link.tx) != 2 {
		t.Fatal("reset retained rule state")
	}
}

type consumerMemory []byte

func (m consumerMemory) Read(address uint64, data []byte) error {
	if address > uint64(len(m)) || uint64(len(data)) > uint64(len(m))-address {
		return fmt.Errorf("test DMA read outside memory: address %d, bytes %d", address, len(data))
	}
	copy(data, m[address:])
	return nil
}
func (m consumerMemory) Write(address uint64, data []byte) error {
	if address > uint64(len(m)) || uint64(len(data)) > uint64(len(m))-address {
		return fmt.Errorf("test DMA write outside memory: address %d, bytes %d", address, len(data))
	}
	copy(m[address:], data)
	return nil
}

type consumerLink struct{ rx, tx [][]byte }

func (l *consumerLink) TryTransmit(frame []byte) bool {
	l.tx = append(l.tx, bytes.Clone(frame))
	return true
}
func (l *consumerLink) TryReceive() ([]byte, bool) {
	if len(l.rx) == 0 {
		return nil, false
	}
	frame := l.rx[0]
	l.rx = l.rx[1:]
	return frame, true
}

type consumerDevice struct {
	engine *eswitch.Engine
	memory consumerMemory
	link   *consumerLink
}

func newConsumer(t *testing.T) *consumerDevice {
	t.Helper()
	c := &consumerDevice{memory: make(consumerMemory, 1<<20), link: &consumerLink{}}
	var err error
	c.engine, err = eswitch.New(c.memory)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.engine.Close)
	if err := c.engine.DeclareSFs(); err != nil {
		t.Fatal(err)
	}
	c.engine.SetSwitchManager(0x0200000012345678)
	c.engine.SetPacketLink(c.link)
	return c
}
func (c *consumerDevice) initialize(t *testing.T) {
	t.Helper()
	c.write(t, 0x10, 0)
	c.write(t, 0x14, 0x1000)
	c.command(t, 0x104, make([]byte, 16), 16)
	issi := make([]byte, 16)
	issi[11] = 1
	c.command(t, 0x10b, issi, 16)
	c.command(t, 0x102, make([]byte, 32), 16)
}
func (c *consumerDevice) write(t *testing.T, offset uint64, value uint32) {
	t.Helper()
	if err := c.engine.Write(offset, uint64(bits.ReverseBytes32(value)), 4); err != nil {
		t.Fatal(err)
	}
}
func (c *consumerDevice) receive(t *testing.T, frame []byte) {
	t.Helper()
	c.link.rx = append(c.link.rx, bytes.Clone(frame))
	if err := c.engine.HandleEvents(); err != nil {
		t.Fatal(err)
	}
}
func (c *consumerDevice) id(t *testing.T, opcode uint16, input []byte) uint32 {
	t.Helper()
	return binary.BigEndian.Uint32(c.command(t, opcode, input, 16)[8:])
}

// Linux command revision 5: 64-byte descriptor, 16 inline bytes, followed by
// 512-byte mailbox payloads at 1024-byte-aligned addresses. Use literal wire
// values rather than the engine's private command construction helpers.
func (c *consumerDevice) command(t *testing.T, opcode uint16, input []byte, outputSize int) []byte {
	t.Helper()
	in := bytes.Clone(input)
	binary.BigEndian.PutUint16(in, opcode)
	d := c.memory[0x1000:0x1040]
	clear(d)
	d[0], d[60], d[63] = 7, 0x42, 1
	binary.BigEndian.PutUint32(d[4:], uint32(len(in)))
	binary.BigEndian.PutUint32(d[56:], uint32(outputSize))
	copy(d[16:32], in[:16])
	chain := func(base int, payload []byte) {
		for i := 0; i*512 < len(payload); i++ {
			block := c.memory[base+i*1024 : base+i*1024+576]
			clear(block)
			copy(block[:512], payload[i*512:])
			binary.BigEndian.PutUint32(block[568:], uint32(i))
			block[573] = d[60]
			if (i+1)*512 < len(payload) {
				binary.BigEndian.PutUint64(block[560:], uint64(base+(i+1)*1024))
			}
		}
	}
	if len(in) > 16 {
		binary.BigEndian.PutUint64(d[8:], 0x4000)
		chain(0x4000, in[16:])
	}
	if outputSize > 16 {
		binary.BigEndian.PutUint64(d[48:], 0x8000)
		chain(0x8000, make([]byte, outputSize-16))
	}
	var parity byte
	for _, b := range d {
		parity ^= b
	}
	d[61] = ^parity
	c.write(t, 0x18, 1)
	if d[63] != 0 || d[32] != 0 {
		t.Fatalf("opcode %#x failed: delivery %#x, firmware %#x", opcode, d[63], d[32])
	}
	out := make([]byte, outputSize)
	copy(out, d[32:48])
	for i := 0; 16+i*512 < outputSize; i++ {
		copy(out[16+i*512:], c.memory[0x8000+i*1024:0x8000+i*1024+512])
	}
	return out
}
