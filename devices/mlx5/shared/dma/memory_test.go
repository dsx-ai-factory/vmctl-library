// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dma

import (
	"bytes"
	"errors"
	"testing"

	"github.com/NVIDIA/vmctl/devices/mlx5/shared/protocol"
)

type memory struct {
	data   []byte
	writes int
}

func (m *memory) Read(a uint64, b []byte) error {
	if a > uint64(len(m.data)) || uint64(len(b)) > uint64(len(m.data))-a {
		return errors.New("unmapped")
	}
	copy(b, m.data[a:])
	return nil
}
func (m *memory) Write(a uint64, b []byte) error {
	if a > uint64(len(m.data)) || uint64(len(b)) > uint64(len(m.data))-a {
		return errors.New("unmapped")
	}
	m.writes++
	copy(m.data[a:], b)
	return nil
}
func TestRingWrapPageCrossingAndTruncatedMapping(t *testing.T) {
	m := &memory{data: make([]byte, 0x9000)}
	r := Ring{Pages: []uint64{0x1000, 0x7000}, PageShift: 12, LogSize: 7, LogStride: 6}
	payload := bytes.Repeat([]byte{0x57}, 32)
	if err := r.Transfer(m, 8192-16, payload, true); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(m.data[0x7ff0:0x8000], payload[:16]) || !bytes.Equal(m.data[0x1000:0x1010], payload[16:]) {
		t.Fatal("ring wrap used wrong physical pages")
	}
	if err := r.Transfer(m, 4096-16, payload, true); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(m.data[0x1ff0:0x2000], payload[:16]) || !bytes.Equal(m.data[0x7000:0x7010], payload[16:]) {
		t.Fatal("page crossing used wrong physical pages")
	}
	r.Pages = r.Pages[:1]
	before := m.writes
	if err := r.Transfer(m, 4096-16, payload, true); err == nil || m.writes != before {
		t.Fatal("truncated mapping performed partial DMA")
	}
}
func TestLiveKeyPermissionsAndBoundedPhysicalRange(t *testing.T) {
	ctx := make([]byte, 64)
	for name, v := range map[string]uint64{"lr": 1, "lw": 1, "pd": 7, "mkey_7_0": 0x44, "start_addr": 0x100000, "len": 8192, "access_mode_1_0": 1, "log_page_size": 12} {
		protocol.Set(ctx, "mkc", name, v)
	}
	keys := Keys{Contexts: map[uint32][]byte{1: ctx}, Pages: map[uint32][]uint64{1: {0x1003, 0x7001}}}
	m := &memory{data: make([]byte, 0x9000)}
	payload := bytes.Repeat([]byte{0x67}, 32)
	if ok, err := keys.Transfer(m, 0x144, 7, 0x100ff0, payload, true); err != nil || ok || m.writes != 0 {
		t.Fatal("second-page protection was not preflighted")
	}
	keys.Pages[1][1] |= 2
	if ok, err := keys.Transfer(m, 0x144, 7, 0x100ff0, payload, true); err != nil || !ok {
		t.Fatal(ok, err)
	}
	if !bytes.Equal(m.data[0x1ff0:0x2000], payload[:16]) || !bytes.Equal(m.data[0x7000:0x7010], payload[16:]) {
		t.Fatal("translation")
	}
	protocol.Set(ctx, "mkc", "free", 1)
	if keys.Range(0x144, 7, 0x100ff0, 32, true) {
		t.Fatal("cached invalidated key")
	}
	protocol.Set(ctx, "mkc", "free", 0)
	protocol.Set(ctx, "mkc", "access_mode_1_0", 0)
	if keys.Range(0x144, 7, 0x101ff0, 32, true) || !keys.Range(0x144, 7, 0x100ff0, 32, true) {
		t.Fatal("bounded physical key lost extent")
	}
	if keys.Range(0x144, 8, 0x100ff0, 32, true) || keys.Range(0x145, 7, 0x100ff0, 32, true) {
		t.Fatal("foreign PD or tag accepted")
	}
}
