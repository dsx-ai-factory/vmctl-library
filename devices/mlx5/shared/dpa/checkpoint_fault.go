// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import (
	"context"
	"fmt"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/queue"
)

// CheckpointFault retains typed architectural traps and recognized causes.
// An unknown error is rejected rather than being flattened into a string.
type CheckpointFault struct {
	Kind        string
	PC          uint64
	Instruction uint32
	Cause       string
	Status      byte
	Reason      ThreadStopReason
	Err         *CheckpointFault
}

func encodeCheckpointFault(err error, depth int) (*CheckpointFault, error) {
	if err == nil {
		return nil, nil
	}
	if depth > 16 {
		return nil, fmt.Errorf("DPA fault chain is cyclic or too deep")
	}
	codes := map[error]string{ErrBusy: "busy", ErrRange: "range", ErrPermission: "permission", ErrLimit: "limit", ErrClosed: "closed", queue.ErrSend: "send", queue.ErrReceive: "receive", context.Canceled: "canceled", context.DeadlineExceeded: "deadline"}
	for known, code := range codes {
		if err == known {
			return &CheckpointFault{Kind: code}, nil
		}
	}
	switch v := err.(type) {
	case *Trap:
		if v == nil {
			return nil, fmt.Errorf("nil DPA trap checkpoint")
		}
		cause, err := encodeCheckpointFault(v.Err, depth+1)
		if err != nil {
			return nil, err
		}
		return &CheckpointFault{Kind: "trap", PC: v.PC, Instruction: v.Instruction, Cause: v.Cause, Err: cause}, nil
	case *ProcessExit:
		if v == nil {
			return nil, fmt.Errorf("nil DPA exit checkpoint")
		}
		return &CheckpointFault{Kind: "exit", Status: v.Status}, nil
	case *ThreadStop:
		if v == nil {
			return nil, fmt.Errorf("nil DPA thread-stop checkpoint")
		}
		return &CheckpointFault{Kind: "stop", Reason: v.Reason}, nil
	default:
		return nil, fmt.Errorf("unsupported DPA fault checkpoint type %T", err)
	}
}
func decodeCheckpointFault(v *CheckpointFault, depth int) (error, error) {
	if v == nil {
		return nil, nil
	}
	if depth > 16 {
		return nil, fmt.Errorf("DPA fault chain is too deep")
	}
	codes := map[string]error{"busy": ErrBusy, "range": ErrRange, "permission": ErrPermission, "limit": ErrLimit, "closed": ErrClosed, "send": queue.ErrSend, "receive": queue.ErrReceive, "canceled": context.Canceled, "deadline": context.DeadlineExceeded}
	if err, ok := codes[v.Kind]; ok {
		if v.Err != nil {
			return nil, fmt.Errorf("DPA fault sentinel has a nested cause")
		}
		return err, nil
	}
	switch v.Kind {
	case "trap":
		cause, err := decodeCheckpointFault(v.Err, depth+1)
		if err != nil {
			return nil, err
		}
		return &Trap{PC: v.PC, Instruction: v.Instruction, Cause: v.Cause, Err: cause}, nil
	case "exit":
		return &ProcessExit{Status: v.Status}, nil
	case "stop":
		if v.Reason > ThreadRetrigger {
			return nil, fmt.Errorf("invalid restored DPA stop reason")
		}
		return &ThreadStop{Reason: v.Reason}, nil
	default:
		return nil, fmt.Errorf("unknown DPA fault checkpoint kind %q", v.Kind)
	}
}
