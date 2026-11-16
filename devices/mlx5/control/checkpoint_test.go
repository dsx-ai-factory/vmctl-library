// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package control

import (
	"github.com/NVIDIA/vmctl/pkg/device"
	"testing"
)

func TestCheckpointMailboxRetainsCompletedResult(t *testing.T) {
	m := &Mailbox{role: DPU, state: Ready, result: device.SendQueued}
	m.input[3] = 17
	m.output[9] = 42
	data, err := m.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	restored := &Mailbox{role: DPU}
	if err := restored.Deserialize(data); err != nil {
		t.Fatal(err)
	}
	if restored.state != Ready || restored.result != device.SendQueued || restored.input != m.input || restored.output != m.output {
		t.Fatal("lost control registers")
	}
	other := &Mailbox{role: Host}
	if err := other.Deserialize(data); err == nil {
		t.Fatal("accepted different authority role")
	}
}
