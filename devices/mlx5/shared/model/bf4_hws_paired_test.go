//go:build !connectx9

// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"encoding/hex"
	"testing"
)

const pairedEthernetDefiner = "000000000000000000000000000000000000003d00000000000000000000000008020100000095930000000000000000000000002425000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000f000ffffffffffffff10130000ffffffffffffffffffff000000000000"

// The same dual-uplink DOCA definer used by the mlx5 regression.
func TestBF4IndependentFDBHashDefiners(t *testing.T) {
	desc, err := hex.DecodeString(pairedEthernetDefiner)
	if err != nil || len(desc) != 128 {
		t.Fatal("invalid definer fixture")
	}
	single, _ := bf4HWSManager(t)
	pair := forwardingPair(t)
	for i, m := range []*Model{single, pair.m[0], pair.m[1]} {
		in := hwsRequest(steeringUID(t, m), hwsDefiner, 0, 144)
		copy(in[16:], desc)
		if i == 0 {
			ownerStatus(t, m, 0xa00, in, 16, 0)
			continue
		}
		if m.SetMultiportForwarding(false) != 0 {
			t.Fatal("disable multiport")
		}
		ownerStatus(t, m, 0xa00, in, 16, 3)
		// Outer headers with the bucket masked out remain valid.
		in[16+99] = 0
		ownerStatus(t, m, 0xa00, in, 16, 0)
		copy(in[16:], desc)
		// A standalone C1 transition remains valid.
		clear(in[16+100:])
		ownerStatus(t, m, 0xa00, in, 16, 0)
	}
}

// Model a restored table whose ambiguous rule would otherwise hit.
func TestBF4PairedRestoredBucketMiss(t *testing.T) {
	m := forwardingPair(t).m[0]
	desc, err := hex.DecodeString(pairedEthernetDefiner)
	if err != nil {
		t.Fatal(err)
	}
	def := &hwsLeaf{context: [128]byte(desc), count: 1}
	rtc := &hwsLeaf{count: 1, entries: map[[44]byte]*hwsEntry{}}
	rtc.context[24] = 5
	for _, off := range []int{28, 32, 36} {
		binary.BigEndian.PutUint32(rtc.context[off:], 1)
	}
	binary.BigEndian.PutUint32(rtc.context[44:], 77)
	m.hwsLeaves[resourceKey{hwsDefiner, 1}] = def
	m.hwsLeaves[resourceKey{hwsRTC, 1}] = rtc
	m.hwsLeaves[resourceKey{hwsSTC, 1}] = &hwsLeaf{count: 1}
	m.hwsLeaves[resourceKey{hwsSTE, 1}] = &hwsLeaf{count: 1}
	var match [512]byte
	tag, err := m.selectTagFormat(def, match, 5)
	if err != nil {
		t.Fatal(err)
	}
	rtc.entries[tag] = &hwsEntry{}
	ft := &flowTable{rtcs: [2]uint32{1, 1}}
	hit, miss, _, err := m.rtcMatchHash(ft, match)
	if err != nil || hit != nil || miss != 77 {
		t.Fatalf("hit=%v miss=%d err=%v", hit != nil, miss, err)
	}
}
