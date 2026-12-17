// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package docaflow_test

import (
	"bytes"
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/docaflow"
	"testing"
)

func TestDSCPSetPreservesECNAndChecksums(t *testing.T) {
	for _, tcp := range []bool{false, true} {
		for _, tagged := range []bool{false, true} {
			for ecn := byte(0); ecn < 4; ecn++ {
				for value := uint32(0); value < 64; value++ {
					frame, ip := packet(tcp, tagged)
					frame[ip+1] = 0xa8 | ecn
					before := bytes.Clone(frame)
					got, err := docaflow.Apply(frame, []docaflow.Action{{Operation: docaflow.Set, Field: docaflow.IPv4DSCP, Length: 6, Value: value}})
					if err != nil {
						t.Fatal(err)
					}
					if got[ip+1] != byte(value<<2)|ecn {
						t.Fatal("DSCP/ECN mismatch")
					}
					if fold(got[ip:ip+20]) != fold(frame[ip:ip+20]) || !bytes.Equal(got[ip+20:], frame[ip+20:]) || !bytes.Equal(frame, before) {
						t.Fatal("checksum residual, transport or borrowed input changed")
					}
				}
			}
		}
	}
	// DSCP belongs to the IPv4 header and does not require a TCP/UDP parser.
	frame, ip := packet(false, false)
	frame[ip+9] = 1
	frame = frame[:ip+20]
	binary.BigEndian.PutUint16(frame[ip+2:], 20)
	if _, err := docaflow.Apply(frame, []docaflow.Action{{Operation: docaflow.Set, Field: docaflow.IPv4DSCP, Length: 6, Value: 2}}); err != nil {
		t.Fatal(err)
	}
	for _, a := range []docaflow.Action{{Operation: docaflow.Add, Field: docaflow.IPv4DSCP, Length: 6}, {Operation: docaflow.Set, Field: docaflow.IPv4DSCP, Length: 7}, {Operation: docaflow.Set, Field: docaflow.IPv4DSCP, Offset: 1, Length: 6}} {
		if _, err := docaflow.Apply(frame, []docaflow.Action{a}); err == nil {
			t.Fatal("invalid DSCP operation accepted")
		}
	}
	editor := docaflow.Begin(frame[:ip+19])
	before := bytes.Clone(frame)
	if _, err := editor.Edit(docaflow.Action{Operation: docaflow.Set, Field: docaflow.IPv4DSCP, Length: 6, Value: 2}); err == nil || !bytes.Equal(frame, before) {
		t.Fatal("short IPv4 header did not fail atomically")
	}
}
