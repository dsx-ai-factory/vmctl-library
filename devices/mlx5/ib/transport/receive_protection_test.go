// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package transport

import (
	"bytes"
	"math"
	"testing"
)

func TestReceiveProtectionIsCheckedAtArrivalAndNotifiesBothQPs(t *testing.T) {
	for _, kind := range []string{"invalid-key", "reregistered-before-post", "reregistered-after-post", "overflow"} {
		t.Run(kind, func(t *testing.T) {
			a, b, _, mb := pair(t, RC)
			sge := SGE{Address: 16, Length: 8, Key: 12}
			switch kind {
			case "invalid-key":
				sge.Key++
			case "reregistered-before-post":
				mb.pd++
			case "overflow":
				sge.Address = math.MaxUint64 - 3
			}
			if err := b.PostReceive(4, ReceiveRequest{WorkID: 19, SGEs: []SGE{sge}}); err != nil {
				t.Fatalf("memory was accessed before receive consumption: %v", err)
			}
			if kind == "reregistered-after-post" {
				mb.pd++
			}
			before := bytes.Clone(mb.data)
			if err := a.PostSend(3, SendRequest{WorkID: 23, Inline: []byte("payload!"), Signaled: true}); err != nil {
				t.Fatal(err)
			}
			if err := b.Receive(packet(t, a)); err == nil {
				t.Fatal("invalid receive memory succeeded")
			}
			if !bytes.Equal(before, mb.data) {
				t.Fatal("rejected receive changed guest memory")
			}
			rc, ok := b.NextCompletion()
			if !ok || !rc.Receive || rc.WorkID != 19 || rc.Status != LocalProtectionError {
				t.Fatalf("receiver completion: %+v", rc)
			}
			response := packet(t, b)
			if response.Opcode != OpACK || response.Syndrome != AckOperation {
				t.Fatalf("missing remote-operation NAK: %+v", response)
			}
			if err := a.Receive(response); err != nil {
				t.Fatal(err)
			}
			sc, ok := a.NextCompletion()
			if !ok || sc.Receive || sc.WorkID != 23 || sc.Status != RemoteOperationError {
				t.Fatalf("sender completion: %+v", sc)
			}
		})
	}
}
