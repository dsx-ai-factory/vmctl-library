// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package management

import (
	"testing"
	"time"
)

func TestCheckpointGatewayRetainsRegistersAndMailbox(t *testing.T) {
	g := &Gateway{space: 3, ticket: 7, semaphore: 8, icmdSemaphore: 9, command: 0xabcd0000, sequence: 11, icmdActivity: time.Now()}
	g.mailbox[37] = 42
	data, err := g.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	restored := &Gateway{}
	if err := restored.Deserialize(data); err != nil {
		t.Fatal(err)
	}
	if restored.space != 3 || restored.ticket != 7 || restored.semaphore != 8 || restored.icmdSemaphore != 9 || restored.command != g.command || restored.sequence != 11 || restored.mailbox != g.mailbox {
		t.Fatal("lost management transaction registers")
	}
}
