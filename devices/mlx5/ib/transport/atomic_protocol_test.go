// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package transport

import (
	"encoding/binary"
	"fmt"
	"testing"
)

func TestAtomicOrdinaryACKCannotAdvanceOrRepeatOperation(t *testing.T) {
	for _, operation := range []Operation{CompareSwap, FetchAdd} {
		t.Run(fmt.Sprint(operation), func(t *testing.T) {
			a, b, ma, mb := atomicPair(t)
			binary.LittleEndian.PutUint64(mb.data[64:], 10)
			r := SendRequest{WorkID: 71, Operation: operation, RemoteAddress: 64, RemoteKey: 12, Compare: 10, SwapAdd: 3, SGEs: []SGE{{Address: 32, Length: 8, Key: 11}}, Signaled: true}
			if err := a.PostSend(3, r); err != nil {
				t.Fatal(err)
			}
			request := packet(t, a)
			if err := b.Receive(request); err != nil {
				t.Fatal(err)
			}
			response := packet(t, b)
			ordinary := response
			ordinary.Opcode, ordinary.AtomicResult = OpACK, 0
			if err := a.Receive(ordinary); err == nil {
				t.Fatal("ordinary ACK accepted for an atomic operation")
			}
			q := a.qps[3]
			if q.sendPSN != request.PSN || len(q.sends) != 1 || q.sends[0].packet == nil || q.sends[0].packet.PSN != request.PSN || q.sends[0].offset != 0 {
				t.Fatal("ordinary ACK advanced or discarded the pending atomic")
			}
			if _, ok := a.NextCompletion(); ok {
				t.Fatal("ordinary ACK completed the atomic")
			}
			if _, ok := a.NextPacket(); ok {
				t.Fatal("ordinary ACK generated another atomic request")
			}
			// Losing the proper response still retries the original PSN, whose
			// cached result must be returned without another memory mutation.
			if err := a.Tick(q.sends[0].deadline); err != nil {
				t.Fatal(err)
			}
			retry := packet(t, a)
			if !sameAtomic(request, retry) {
				t.Fatal("atomic retry changed after an ordinary ACK")
			}
			if err := b.Receive(retry); err != nil {
				t.Fatal(err)
			}
			if err := a.Receive(packet(t, b)); err != nil {
				t.Fatal(err)
			}
			c := completion(t, a, false, Success)
			wantRemote := uint64(3)
			if operation == FetchAdd {
				wantRemote = 13
			}
			if c.WorkID != r.WorkID || mb.operations != 1 || binary.LittleEndian.Uint64(mb.data[64:]) != wantRemote || binary.LittleEndian.Uint64(ma.data[32:]) != 10 {
				t.Fatal("atomic response or memory mutation differs after retry")
			}
		})
	}
}

func TestAtomicChangedDuplicateOperandReceivesSequenceNAK(t *testing.T) {
	for _, changed := range []string{"compare", "swap-add"} {
		t.Run(changed, func(t *testing.T) {
			a, b, _, mb := atomicPair(t)
			binary.LittleEndian.PutUint64(mb.data[64:], 10)
			if err := a.PostSend(3, SendRequest{Operation: CompareSwap, RemoteAddress: 64, RemoteKey: 12, Compare: 10, SwapAdd: 20, SGEs: []SGE{{Length: 8, Key: 11}}}); err != nil {
				t.Fatal(err)
			}
			request := packet(t, a)
			if err := b.Receive(request); err != nil {
				t.Fatal(err)
			}
			originalResponse := packet(t, b)
			altered := request
			if changed == "compare" {
				altered.Compare = 20
			} else {
				altered.SwapAdd = 30
			}
			if err := b.Receive(altered); err != nil {
				t.Fatal(err)
			}
			nak := packet(t, b)
			if nak.Opcode != OpACK || nak.Syndrome != AckSequence || nak.PSN != nextPSN(request.PSN) || mb.operations != 1 || binary.LittleEndian.Uint64(mb.data[64:]) != 20 {
				t.Fatalf("changed duplicate was executed or acknowledged as success: %+v", nak)
			}
			if err := b.Receive(request); err != nil {
				t.Fatal(err)
			}
			cached := packet(t, b)
			if cached.Opcode != OpAtomicACK || cached.AtomicResult != originalResponse.AtomicResult || mb.operations != 1 {
				t.Fatal("changed duplicate replaced the valid cached response")
			}
		})
	}
}
