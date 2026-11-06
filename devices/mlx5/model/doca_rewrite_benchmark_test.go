// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package model

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"testing"

	"github.com/nvidia-dev/vmctl/devices/docaflow"
)

var benchmarkRewriteFrame []byte

// Compare the shared executor with the mlx5 adapter using the same actions.
// This does not model queueing, transport, flow lookup, or guest DMA costs.
func BenchmarkDOCARewrite(b *testing.B) {
	request, err := os.ReadFile("testdata/doca-route-pattern.bin")
	if err != nil {
		b.Fatal(err)
	}
	routeOps := make([][8]byte, int(request[32]))
	for i := range routeOps {
		copy(routeOps[i][:], request[48+i*8:56+i*8])
	}
	cases := []struct {
		name    string
		ops     [][8]byte
		values  []uint32
		actions []docaflow.Action
	}{
		{"TTL", [][8]byte{{0x20, 0xa, 0, 8}}, []uint32{255}, []docaflow.Action{
			{Operation: docaflow.Add, Field: docaflow.IPv4TTL, Length: 8, Value: 255},
		}},
		{"Route", routeOps, []uint32{0x10, 0x02dca000, 0x55, 0x02dca000, 255}, []docaflow.Action{
			{Operation: docaflow.Set, Field: docaflow.DestinationMACLower, Length: 16, Value: 0x10},
			{Operation: docaflow.Set, Field: docaflow.DestinationMACUpper, Length: 32, Value: 0x02dca000},
			{Operation: docaflow.Set, Field: docaflow.SourceMACLower, Length: 16, Value: 0x55},
			{Operation: docaflow.Set, Field: docaflow.SourceMACUpper, Length: 32, Value: 0x02dca000},
			{Operation: docaflow.Add, Field: docaflow.IPv4TTL, Length: 8, Value: 255},
		}},
		{"NAT", [][8]byte{{0x10, 0x15, 0, 0}, {0x10, 0x16, 0, 0}, {0x10, 8, 0, 16}, {0x10, 9, 0, 16}}, []uint32{0xcb00710a, 0xcb007114, 20003, 20004}, []docaflow.Action{
			{Operation: docaflow.Set, Field: docaflow.IPv4Source, Length: 32, Value: 0xcb00710a},
			{Operation: docaflow.Set, Field: docaflow.IPv4Destination, Length: 32, Value: 0xcb007114},
			{Operation: docaflow.Set, Field: docaflow.TCPSourcePort, Length: 16, Value: 20003},
			{Operation: docaflow.Set, Field: docaflow.TCPDestinationPort, Length: 16, Value: 20004},
		}},
	}
	for _, size := range []int{64, 1500, 9000} {
		frame := allocationTCPFrame(size)
		original := bytes.Clone(frame)
		b.Run(fmt.Sprintf("%d/Clone", size), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				benchmarkRewriteFrame = docaflow.New(frame).Bytes()
			}
		})
		for _, tc := range cases {
			args := make([]byte, len(tc.values)*8)
			for i, value := range tc.values {
				binary.BigEndian.PutUint32(args[i*8+4:], value)
			}
			edit := &patternEdit{pattern: &hwsLeaf{pattern: tc.ops}, argument: &hwsLeaf{argData: args}}
			if !edit.pattern.prepareRewrite() {
				b.Fatalf("%s fixture does not select the shared executor", tc.name)
			}
			expected, err := docaflow.Apply(frame, tc.actions)
			if err != nil {
				b.Fatal(err)
			}
			initial := packetMatch(frame)
			match := initial
			p := flowPacket{frame: frame}
			if err := p.applyRewritePattern(edit, &match); err != nil {
				b.Fatal(err)
			}
			if !bytes.Equal(p.frame, expected) || !bytes.Equal(frame, original) || bytes.Equal(expected, frame) {
				b.Fatalf("%s fixture did not perform an atomic rewrite", tc.name)
			}
			b.Run(fmt.Sprintf("%d/%s/Library", size, tc.name), func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					got, err := docaflow.Apply(frame, tc.actions)
					if err != nil {
						b.Fatal(err)
					}
					benchmarkRewriteFrame = got
				}
			})
			b.Run(fmt.Sprintf("%d/%s/Adapter", size, tc.name), func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					p := flowPacket{frame: frame}
					match := initial
					if !edit.pattern.prepareRewrite() {
						b.Fatal("rewrite dispatch changed")
					}
					if err := p.applyRewritePattern(edit, &match); err != nil {
						b.Fatal(err)
					}
					benchmarkRewriteFrame = p.frame
				}
			})
			b.Run(fmt.Sprintf("%d/%s/AdapterOwned", size, tc.name), func(b *testing.B) {
				owned := bytes.Clone(frame)
				b.ReportAllocs()
				// Restore the edited header so every iteration applies real changes.
				for b.Loop() {
					copy(owned[:min(len(owned), 64)], frame)
					p := flowPacket{frame: owned, owned: true}
					match := initial
					if err := p.applyRewritePattern(edit, &match); err != nil {
						b.Fatal(err)
					}
					benchmarkRewriteFrame = p.frame
				}
			})
		}
	}
}
