// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package transport

import (
	"reflect"
	"testing"
	"time"
)

func TestSequenceNAKRetainsFiniteRetryLimitWithDisabledACKTimer(t *testing.T) {
	for _, timeout := range []time.Duration{0, time.Millisecond} {
		for _, retries := range []uint8{0, 2} {
			t.Run(timeout.String()+"/retries-"+string(rune('0'+retries)), func(t *testing.T) {
				a, b, _, _ := pair(t, RC)
				config, err := a.QP(3)
				if err != nil {
					t.Fatal(err)
				}
				config.Timeout, config.Retry = timeout, retries
				if err := a.ModifyQP(config); err != nil {
					t.Fatal(err)
				}
				for _, id := range []uint64{5, 6} {
					if err := a.PostSend(3, SendRequest{WorkID: id, Operation: Send, SGEs: []SGE{{Length: 8, Key: 11}}}); err != nil {
						t.Fatal(err)
					}
				}
				request := packet(t, a)
				nak := b.basePacket(b.qps[4])
				nak.Opcode, nak.PSN, nak.Syndrome = OpACK, request.PSN, AckSequence
				for attempt := uint8(0); attempt <= retries; attempt++ {
					if err := a.Receive(nak); err != nil {
						t.Fatal(err)
					}
					if err := a.Tick(a.now); err != nil {
						t.Fatal(err)
					}
					if attempt < retries {
						if retry := packet(t, a); !reflect.DeepEqual(retry, request) {
							t.Fatalf("NAK retransmission changed the request: %+v", retry)
						}
						if completion, ok := a.NextCompletion(); ok {
							t.Fatalf("NAK retry completed before exhaustion: %+v", completion)
						}
					}
				}
				if result := completion(t, a, false, RetryExceeded); result.WorkID != 5 {
					t.Fatalf("wrong failed work: %+v", result)
				}
				if result := completion(t, a, false, Flushed); result.WorkID != 6 {
					t.Fatalf("wrong flushed work: %+v", result)
				}
				if a.qps[3].config.State != Error || a.buffered != 0 || len(a.qps[3].sends) != 0 {
					t.Fatal("sequence NAK exhaustion retained live work or buffered data")
				}
				if err := a.Tick(a.now.Add(time.Hour)); err != nil {
					t.Fatal(err)
				}
				if _, ok := a.NextPacket(); ok {
					t.Fatal("failed QP retransmitted after exhaustion")
				}
				if _, ok := a.NextCompletion(); ok {
					t.Fatal("duplicate completion after retry exhaustion")
				}
			})
		}
	}
}

func TestDisabledACKTimerRemainsCancellable(t *testing.T) {
	for _, action := range []string{"error", "reset", "destroy", "disconnect"} {
		t.Run(action, func(t *testing.T) {
			a, _, _, _ := pair(t, RC)
			disableACKTimeout(t, a, 3)
			for _, request := range []SendRequest{
				{WorkID: 1, Operation: Send, SGEs: []SGE{{Length: 8, Key: 11}}},
				{WorkID: 2, Operation: Read, SGEs: []SGE{{Length: 8, Key: 11}}, RemoteKey: 12},
			} {
				if err := a.PostSend(3, request); err != nil {
					t.Fatal(err)
				}
			}
			_ = packet(t, a) // Lose the request and leave both operations pending.
			if err := a.Tick(a.now.Add(24 * time.Hour)); err != nil {
				t.Fatal(err)
			}
			if _, ok := a.NextCompletion(); ok {
				t.Fatal("disabled ACK timer completed lost work")
			}
			var err error
			switch action {
			case "error", "reset":
				config, queryErr := a.QP(3)
				if queryErr != nil {
					t.Fatal(queryErr)
				}
				config.State = Error
				if action == "reset" {
					config.State = Reset
				}
				err = a.ModifyQP(config)
			case "destroy":
				err = a.DestroyQP(3)
			case "disconnect":
				err = a.Disconnect()
			}
			if err != nil {
				t.Fatal(err)
			}
			if a.buffered != 0 {
				t.Fatal("cancellation retained buffered send data")
			}
			if q := a.qps[3]; q != nil && (len(q.sends) != 0 || q.incoming != nil || q.reply != nil) {
				t.Fatal("cancellation retained active requests")
			}
			if action == "error" || action == "disconnect" {
				status := Flushed
				if action == "disconnect" {
					status = RetryExceeded
				}
				if result := completion(t, a, false, status); result.WorkID != 1 {
					t.Fatalf("wrong cancelled work: %+v", result)
				}
				if result := completion(t, a, false, Flushed); result.WorkID != 2 {
					t.Fatalf("wrong queued work: %+v", result)
				}
			}
			if err := a.Tick(a.now.Add(24 * time.Hour)); err != nil {
				t.Fatal(err)
			}
			if _, ok := a.NextPacket(); ok {
				t.Fatal("cancelled QP emitted another packet")
			}
			if _, ok := a.NextCompletion(); ok {
				t.Fatal("cancellation left an unexpected completion")
			}
		})
	}
}
