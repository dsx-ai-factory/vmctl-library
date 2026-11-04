// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package transport

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"testing"
)

func TestAtomicResultRegistrationRevokedWhileReplyIsInFlight(t *testing.T) {
	for _, operation := range []Operation{CompareSwap, FetchAdd} {
		for _, revoke := range []string{"key", "pd", "write-permission"} {
			t.Run(fmt.Sprintf("operation-%d-%s", operation, revoke), func(t *testing.T) {
				a, b, ma, mb := atomicPair(t)
				binary.LittleEndian.PutUint64(mb.data[64:], 10)
				for i := uint64(0); i < 3; i++ {
					if err := a.PostSend(3, SendRequest{WorkID: 71 + i, Operation: operation,
						RemoteAddress: 64, RemoteKey: 12, Compare: 10, SwapAdd: 3,
						SGEs: []SGE{{Address: 32 + i*8, Length: 8, Key: 11}}, Signaled: true}); err != nil {
						t.Fatal(err)
					}
				}
				if err := b.Receive(packet(t, a)); err != nil {
					t.Fatal(err)
				}
				response := packet(t, b)
				before := bytes.Clone(ma.data)
				switch revoke {
				case "key":
					ma.key++
				case "pd":
					ma.pd++
				case "write-permission":
					ma.access[LocalWrite] = false
				}
				if err := a.Receive(response); err != nil {
					t.Fatal(err)
				}
				for i := uint64(0); i < 3; i++ {
					status := Flushed
					if i == 0 {
						status = LocalProtectionError
					}
					c := completion(t, a, false, status)
					if c.WorkID != 71+i || c.Operation != operation || c.Err == nil {
						t.Fatalf("incorrect ordered retirement: %+v", c)
					}
				}
				wantRemote := uint64(3)
				if operation == FetchAdd {
					wantRemote = 13
				}
				if !bytes.Equal(before, ma.data) || ma.writes != 0 || mb.operations != 1 || binary.LittleEndian.Uint64(mb.data[64:]) != wantRemote {
					t.Fatal("revoked result MR was written or queued atomics reached the responder")
				}
				if a.qps[3].config.State != Error || len(a.qps[3].sends) != 0 || a.Pending() || a.buffered != 0 || b.qps[4].config.State != RTS {
					t.Fatal("result DMA failure did not terminate only the requester queue")
				}
				if err := a.Receive(response); err == nil {
					t.Fatal("late atomic response was accepted by the failed requester")
				}
				if _, ok := a.NextCompletion(); ok {
					t.Fatal("late response completed failed work twice")
				}
			})
		}
	}
}

func TestSixteenQueuedReadAndAtomicOperationsRecoverLostReplies(t *testing.T) {
	for name, operations := range map[string][]Operation{
		"read": {Read}, "compare-swap": {CompareSwap}, "fetch-add": {FetchAdd},
		"mixed": {Read, CompareSwap, FetchAdd},
	} {
		t.Run(name, func(t *testing.T) {
			a, b, ma, mb := atomicPair(t)
			a.config.QueueDepth = 16
			// Cross the 24-bit PSN boundary while exercising the queue. A READ
			// uses two response PSNs; an atomic uses exactly one.
			a.qps[3].sendPSN, b.qps[4].receivePSN = PSNMask-7, PSNMask-7
			binary.LittleEndian.PutUint64(mb.data[64:], 100)
			var expected [16][]byte
			var requests [16]SendRequest
			atomicCount, nextValue := 0, uint64(100)
			for i := range requests {
				op := operations[i%len(operations)]
				r := SendRequest{WorkID: uint64(i + 1), Operation: op, RemoteKey: 12,
					RemoteAddress: 64, Compare: nextValue, SwapAdd: nextValue + 1, Signaled: true}
				if op == Read {
					r.RemoteAddress = uint64(512 + i*512)
					expected[i] = bytes.Repeat([]byte{byte(i + 1)}, 300)
					copy(mb.data[r.RemoteAddress:], expected[i])
				} else {
					expected[i] = make([]byte, 8)
					binary.LittleEndian.PutUint64(expected[i], nextValue)
					if op == FetchAdd {
						r.SwapAdd = 1
					}
					nextValue++
					atomicCount++
				}
				r.SGEs = []SGE{{Address: uint64(i * 512), Length: uint32(len(expected[i])), Key: 11}}
				requests[i] = r
				if err := a.PostSend(3, r); err != nil {
					t.Fatal(err)
				}
			}
			if err := a.PostSend(3, requests[0]); !errors.Is(err, ErrCapacity) {
				t.Fatalf("full queue did not preserve its bound: %v", err)
			}
			for i, r := range requests {
				request := packet(t, a)
				if err := b.Receive(request); err != nil {
					t.Fatal(err)
				}
				var response Packet
				if r.Operation == Read {
					if err := a.Receive(packet(t, b)); err != nil {
						t.Fatal(err)
					}
					if err := b.Tick(b.now); err != nil {
						t.Fatal(err)
					}
				}
				response = packet(t, b)
				// Lose every final response, including after a partial READ. Change
				// its source memory so only replay of the saved snapshot can pass.
				if r.Operation == Read {
					clear(mb.data[r.RemoteAddress : r.RemoteAddress+uint64(len(expected[i]))])
				}
				if len(a.qps[3].sends) != 16-i || len(a.completions) != 0 {
					t.Fatal("lost reply retired or reordered queued work")
				}
				if err := a.Tick(a.qps[3].sends[0].deadline); err != nil {
					t.Fatal(err)
				}
				retry := packet(t, a)
				originalWire, _ := Marshal(request)
				retryWire, _ := Marshal(retry)
				if !bytes.Equal(originalWire, retryWire) {
					t.Fatal("retry changed the request or its PSN")
				}
				if err := b.Receive(retry); err != nil {
					t.Fatal(err)
				}
				if r.Operation == Read {
					if err := a.Receive(packet(t, b)); err != nil {
						t.Fatal(err)
					}
					if err := b.Tick(b.now); err != nil {
						t.Fatal(err)
					}
				}
				if err := a.Receive(packet(t, b)); err != nil {
					t.Fatal(err)
				}
				c := completion(t, a, false, Success)
				if c.WorkID != r.WorkID || c.Operation != r.Operation || c.Length != uint32(len(expected[i])) || !bytes.Equal(ma.data[i*512:i*512+len(expected[i])], expected[i]) {
					t.Fatalf("lost reply changed result/order for work %d: %+v", i, c)
				}
				// A delayed original reply may arrive after the next work starts.
				if err := a.Receive(response); err != nil {
					t.Fatal(err)
				}
				if _, ok := a.NextCompletion(); ok {
					t.Fatal("delayed original response completed work twice")
				}
			}
			if mb.operations != atomicCount || binary.LittleEndian.Uint64(mb.data[64:]) != nextValue {
				t.Fatal("lost atomic reply repeated a remote mutation")
			}
			if a.Pending() || b.Pending() || a.qps[3].config.State != RTS || b.qps[4].config.State != RTS || a.qps[3].sendPSN != b.qps[4].receivePSN {
				t.Fatal("queues did not quiesce with matching wrapped PSNs")
			}
		})
	}
}
