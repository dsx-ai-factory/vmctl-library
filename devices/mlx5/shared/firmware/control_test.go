// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package firmware

import (
	"bytes"
	"encoding/binary"
	"testing"
	"time"
)

func mcc(t *testing.T, c *Controller, command byte, handle, size uint32) (byte, []byte) {
	t.Helper()
	p := make([]byte, 32)
	p[3] = command
	binary.BigEndian.PutUint32(p[8:], handle)
	binary.BigEndian.PutUint32(p[16:], size)
	status, handled := c.Register(0x9062, command != 0, p)
	if !handled {
		t.Fatal("MCC not handled")
	}
	return status, p
}
func sendData(t *testing.T, c *Controller, handle, offset uint32, data []byte) byte {
	t.Helper()
	p := make([]byte, 144)
	binary.BigEndian.PutUint32(p, handle)
	binary.BigEndian.PutUint32(p[4:], offset)
	binary.BigEndian.PutUint16(p[10:], uint16(len(data)))
	for i := 0; i < len(data); i += 4 {
		binary.BigEndian.PutUint32(p[16+i:], binary.LittleEndian.Uint32(data[i:]))
	}
	status, _ := c.Register(0x9063, true, p)
	return status
}
func TestFirmwareTransferRequiresCompleteDurableReplies(t *testing.T) {
	c, err := NewController([]uint32{16})
	if err != nil {
		t.Fatal(err)
	}
	_, query := mcc(t, c, 0, 0, 0)
	handle := binary.BigEndian.Uint32(query[8:])
	if st, _ := mcc(t, c, 1, handle, 0); st != 0 {
		t.Fatal(st)
	}
	if st, _ := mcc(t, c, 3, handle, 20); st == 0 {
		t.Fatal("out-of-catalog size accepted")
	}
	if st, _ := mcc(t, c, 3, handle, 16); st != 0 {
		t.Fatal(st)
	}
	body := []byte("12345678abcdefgh")
	if st := sendData(t, c, handle+1, 0, body); st == 0 {
		t.Fatal("foreign handle accepted")
	}
	if st := sendData(t, c, handle, 4, body[:4]); st == 0 {
		t.Fatal("out-of-order chunk accepted")
	}
	if st := sendData(t, c, handle, 0, body[:8]); st != 0 {
		t.Fatal(st)
	}
	if st, _ := mcc(t, c, 4, handle, 0); st == 0 {
		t.Fatal("incomplete transfer verified")
	}
	if st := sendData(t, c, handle, 8, body[8:]); st != 0 {
		t.Fatal(st)
	}
	if st, _ := mcc(t, c, 4, handle, 0); st != 8 {
		t.Fatal(st)
	}
	request := <-c.Requests
	if request.Operation != Stage || !bytes.Equal(request.Data, body) {
		t.Fatalf("MFT dword order lost: %x", request.Data)
	}
	_, query = mcc(t, c, 0, handle, 0)
	if query[15] != 4 {
		t.Fatal("verification acknowledged before durable stage")
	}
	if st, _ := mcc(t, c, 6, handle, 0); st == 0 {
		t.Fatal("activation accepted before verified staging")
	}
	digest := [32]byte{1, 2, 3}
	c.Replies <- Reply{Epoch: request.Epoch, Operation: Stage, Digest: digest}
	_, query = mcc(t, c, 0, handle, 0)
	if query[15] != 1 {
		t.Fatal("durable stage did not release verification state")
	}
	if st, _ := mcc(t, c, 4, handle, 0); st != 0 {
		t.Fatal("durable verify retry was not acknowledged", st)
	}
	if st, _ := mcc(t, c, 6, handle, 0); st != 0 {
		t.Fatal(st)
	}
	activation := <-c.Requests
	if activation.Operation != Activate || activation.Digest != digest {
		t.Fatal("wrong retained image selected")
	}
	if st, _ := mcc(t, c, 2, handle, 0); st != 8 {
		t.Fatal("release acknowledged before durable selection")
	}
	if st, _ := mcc(t, c, 8, handle, 0); st != 8 {
		t.Fatal("activation commit was falsely cancelled")
	}
	c.Replies <- Reply{Epoch: activation.Epoch, Operation: Activate, Digest: digest}
	if st, _ := mcc(t, c, 2, handle, 0); st != 0 {
		t.Fatal("durable selection did not permit release")
	}
}
func TestFirmwareResetDropsStaleCompletionAndWaitersDoNotRenewLock(t *testing.T) {
	c, _ := NewController([]uint32{4})
	now := time.Now()
	c.now = func() time.Time { return now }
	_, query := mcc(t, c, 0, 0, 0)
	handle := binary.BigEndian.Uint32(query[8:])
	mcc(t, c, 1, handle, 0)
	now = now.Add(9 * time.Second)
	mcc(t, c, 0, 0, 0)
	now = now.Add(2 * time.Second)
	_, query = mcc(t, c, 0, 0, 0)
	if query[15] != 0 {
		t.Fatal("status waiter kept abandoned owner alive")
	}
	handle = binary.BigEndian.Uint32(query[8:])
	mcc(t, c, 1, handle, 0)
	mcc(t, c, 3, handle, 4)
	body := []byte{0x10, 0x20, 0x30, 0x40}
	if st := sendData(t, c, handle, 0, body); st != 0 {
		t.Fatal(st)
	}
	mcc(t, c, 4, handle, 0)
	request := <-c.Requests
	c.Reset()
	if !bytes.Equal(request.Data, body) {
		t.Fatal("reset mutated a worker-owned buffer")
	}
	c.Replies <- Reply{Epoch: request.Epoch, Operation: Stage, Digest: [32]byte{1}}
	_, query = mcc(t, c, 0, 0, 0)
	if query[15] != 0 || c.verified != [32]byte{} {
		t.Fatal("stale worker completion resurrected reset session")
	}
}

func TestFailedActivationCannotBeAcknowledgedByRelease(t *testing.T) {
	c, _ := NewController([]uint32{4})
	_, p := mcc(t, c, 0, 0, 0)
	handle := binary.BigEndian.Uint32(p[8:])
	mcc(t, c, 1, handle, 0)
	mcc(t, c, 3, handle, 4)
	sendData(t, c, handle, 0, []byte{1, 2, 3, 4})
	mcc(t, c, 4, handle, 0)
	stage := <-c.Requests
	c.Replies <- Reply{Epoch: stage.Epoch, Operation: Stage, Digest: [32]byte{1}}
	if st, _ := mcc(t, c, 4, handle, 0); st != 0 {
		t.Fatal(st)
	}
	if st, _ := mcc(t, c, 6, handle, 0); st != 0 {
		t.Fatal(st)
	}
	activation := <-c.Requests
	c.Replies <- Reply{Epoch: activation.Epoch, Operation: Activate, ErrorCode: 1}
	if st, p := mcc(t, c, 2, handle, 0); st != 7 || p[14] != 1 {
		t.Fatalf("failed selection acknowledged: %d %x", st, p)
	}
	if st, _ := mcc(t, c, 8, handle, 0); st != 0 {
		t.Fatal("failed session cannot cancel", st)
	}
	if st, _ := mcc(t, c, 2, handle, 0); st != 0 {
		t.Fatal("cancelled session cannot release", st)
	}
}
