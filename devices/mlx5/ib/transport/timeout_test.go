// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package transport

import (
	"bytes"
	"testing"
	"time"
)

func disableACKTimeout(t *testing.T, e *Engine, qpn uint32) {
	t.Helper()
	c, err := e.QP(qpn)
	if err != nil {
		t.Fatal(err)
	}
	c.Timeout = 0
	if err := e.ModifyQP(c); err != nil {
		t.Fatal(err)
	}
}

func TestZeroACKTimeoutSurvivesCreateAndModify(t *testing.T) {
	a, _, _, _ := pair(t, RC)
	c := QPConfig{QPN: 20, MTU: 256}
	if err := a.CreateQP(c); err != nil {
		t.Fatal(err)
	}
	created, err := a.QP(c.QPN)
	if err != nil || created.Timeout != 0 {
		t.Fatalf("created timeout=%v error=%v", created.Timeout, err)
	}
	disableACKTimeout(t, a, 3)
	current, err := a.QP(3)
	if err != nil || current.Timeout != 0 {
		t.Fatalf("modified timeout=%v error=%v", current.Timeout, err)
	}
}

func TestZeroACKTimeoutWaitsForDelayedLargeRead(t *testing.T) {
	a, b, ma, mb := pair(t, RC)
	disableACKTimeout(t, a, 3)
	const size = 512 << 10
	ma.data, mb.data = make([]byte, size), make([]byte, size)
	for i := range mb.data {
		mb.data[i] = byte(i*31 + i/256)
	}
	if err := a.PostSend(3, SendRequest{Operation: Read, SGEs: []SGE{{Length: size, Key: 11}}, RemoteKey: 12, Signaled: true}); err != nil {
		t.Fatal(err)
	}
	request := packet(t, a)
	if err := b.Receive(request); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < size/256; i++ {
		// Deliberately exceed any former default timeout between every response.
		if err := a.Tick(a.now.Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
		if p, ok := a.NextPacket(); ok {
			t.Fatalf("disabled ACK timer retransmitted at segment %d: %+v", i, p)
		}
		if c, ok := a.NextCompletion(); ok {
			t.Fatalf("delayed READ completed early at segment %d: %+v", i, c)
		}
		if err := b.Tick(b.now); err != nil {
			t.Fatal(err)
		}
		if err := a.Receive(packet(t, b)); err != nil {
			t.Fatal(err)
		}
	}
	completion(t, a, false, Success)
	if !bytes.Equal(ma.data, mb.data) {
		t.Fatal("delayed large READ payload differs")
	}
}

func TestZeroACKTimeoutStillRetriesSequenceNAK(t *testing.T) {
	a, b, ma, mb := pair(t, RC)
	disableACKTimeout(t, a, 3)
	copy(ma.data, "hello")
	if err := b.PostReceive(4, ReceiveRequest{SGEs: []SGE{{Length: 5, Key: 12}}}); err != nil {
		t.Fatal(err)
	}
	if err := a.PostSend(3, SendRequest{Operation: Send, SGEs: []SGE{{Length: 5, Key: 11}}, Signaled: true}); err != nil {
		t.Fatal(err)
	}
	request := packet(t, a)
	if err := a.Tick(a.now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, ok := a.NextPacket(); ok {
		t.Fatal("disabled ACK timer retransmitted SEND")
	}
	nak := b.basePacket(b.qps[4])
	nak.Opcode, nak.PSN, nak.Syndrome = OpACK, request.PSN, AckSequence
	if err := a.Receive(nak); err != nil {
		t.Fatal(err)
	}
	if err := a.Tick(a.now); err != nil {
		t.Fatal(err)
	}
	retry := packet(t, a)
	if retry.PSN != request.PSN || !bytes.Equal(retry.Payload, request.Payload) {
		t.Fatal("sequence NAK retry changed the request")
	}
	if err := a.Tick(a.now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, ok := a.NextPacket(); ok {
		t.Fatal("sequence NAK retry reenabled the ACK timer")
	}
	if err := b.Receive(retry); err != nil {
		t.Fatal(err)
	}
	pump(t, a, b)
	completion(t, a, false, Success)
	completion(t, b, true, Success)
	if string(mb.data[:5]) != "hello" {
		t.Fatal("sequence NAK recovery payload differs")
	}
}
