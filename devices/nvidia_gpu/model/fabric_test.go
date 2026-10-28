// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"bytes"
	"encoding/binary"
	"testing"
)

const testGUID uint64 = 0x0a00000000000001

// stateFrame builds a state frame as FABRIC.md lays it out, independently of
// nvos-sim, so both sides are checked against the document.
func stateFrame(guid uint64, state uint8, clique uint32, uuid [16]byte) []byte {
	frame := make([]byte, 60)
	copy(frame[0:6], bytes.Repeat([]byte{0xff}, 6))
	copy(frame[6:12], []byte{2, 0xaa, 0, 0, 0, 1})
	frame[12], frame[13] = 0x88, 0xb5
	payload := frame[14:]
	copy(payload, "NVFB\x01\x02\x00\x00")
	binary.BigEndian.PutUint64(payload[8:16], guid)
	binary.BigEndian.PutUint32(payload[16:20], 7)
	payload[20] = state
	binary.BigEndian.PutUint32(payload[24:28], clique)
	copy(payload[28:44], uuid[:])
	return frame
}

func TestParseStateReadsTheSwitchsFrame(t *testing.T) {
	uuid := [16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	info, err := ParseState(stateFrame(testGUID, FabricCompleted, 32766, uuid), testGUID)
	if err != nil {
		t.Fatal(err)
	}
	want := FabricInfo{State: FabricCompleted, CliqueID: 32766, ClusterUUID: uuid}
	if info != want {
		t.Fatalf("ParseState() = %+v, want %+v", info, want)
	}
}

func TestParseStateRejectsOtherFrames(t *testing.T) {
	good := stateFrame(testGUID, FabricCompleted, 1, [16]byte{})
	mutate := func(change func([]byte)) []byte {
		frame := append([]byte(nil), good...)
		change(frame)
		return frame
	}
	for _, tt := range []struct {
		name  string
		frame []byte
		want  string
	}{
		{"short", good[:40], "frame too short for a fabric state: 40 bytes"},
		{"IPv4", mutate(func(f []byte) { f[12], f[13] = 0x08, 0x00 }), "not a fabric frame: EtherType 0x0800"},
		{"magic", mutate(func(f []byte) { f[14] = 'X' }), `fabric frame has the wrong magic: "XVFB"`},
		{"version", mutate(func(f []byte) { f[18] = 2 }), "unsupported fabric protocol version\n  expected: 1\n  actual: 2"},
		{"hello", mutate(func(f []byte) { f[19] = 1 }), "fabric frame is not a state: kind 1"},
		{"another GPU", stateFrame(testGUID+1, FabricCompleted, 1, [16]byte{}),
			"fabric state is for another GPU\n  expected fabric GUID: 0x0a00000000000001\n  actual: 0x0a00000000000002"},
		{"state out of range", stateFrame(testGUID, 9, 1, [16]byte{}), "fabric state is out of range: 9"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseState(tt.frame, testGUID)
			if err == nil || err.Error() != tt.want {
				t.Fatalf("ParseState() error = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestHelloFrameFollowsTheLinkProtocol(t *testing.T) {
	mac := LinkMAC(testGUID)
	if mac != [6]byte{0x02, 0, 0, 0, 0, 0x01} {
		t.Fatalf("LinkMAC() = %x", mac)
	}
	if other := LinkMAC(testGUID + 1); other == mac {
		t.Fatal("two GPUs share a link MAC")
	}
	frame := HelloFrame(mac, testGUID)
	if len(frame) != 60 {
		t.Fatalf("hello is %d bytes, want 60", len(frame))
	}
	want := append([]byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x02, 0, 0, 0, 0, 0x01, 0x88, 0xb5}, []byte("NVFB\x01\x01\x00\x00")...)
	want = append(want, 0x0a, 0, 0, 0, 0, 0, 0, 1)
	if !bytes.Equal(frame[:len(want)], want) {
		t.Fatalf("hello header = %x, want %x", frame[:len(want)], want)
	}
	if !bytes.Equal(frame[len(want):], make([]byte, 60-len(want))) {
		t.Fatal("hello padding is not zero")
	}
}

func TestFabricRemembersWhetherTheSwitchSpoke(t *testing.T) {
	fabric := NewFabric()
	if fabric.Received() {
		t.Fatal("a new GPU has heard from the switch")
	}
	if fabric.Apply(Detached) {
		t.Fatal("the switch confirming the initial state is not a change")
	}
	if !fabric.Received() {
		t.Fatal("an applied state was not recorded as received")
	}
	fabric.ForgetReceived()
	if fabric.Received() {
		t.Fatal("ForgetReceived did not make the GPU ask again")
	}
	if info, generation := fabric.Snapshot(); info != Detached || generation != 0 {
		t.Fatalf("Snapshot() = %+v, %d", info, generation)
	}
}
