// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: MIT

package main

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/NVIDIA/vmctl/pkg/device"
)

type testBoard struct {
	device.VMD
	actions []string
	fail    string
}
type testRail struct {
	device.ChipPowerController
	board *testBoard
	port  string
}

func (b *testBoard) Chip(_ context.Context, port string) (device.ChipPower, error) {
	return testRail{board: b, port: port}, nil
}
func (p testRail) apply(action string) error {
	step := p.port + " " + action
	p.board.actions = append(p.board.actions, step)
	if step == p.board.fail {
		return errors.New(step)
	}
	return nil
}
func (p testRail) PowerOff(context.Context) error { return p.apply("off") }
func (p testRail) EnsureOn(context.Context) error { return p.apply("on") }
func TestBoardCycle(t *testing.T) {
	actions := []string{"compute off", "dpu off", "dpu_bmc off", "dpu_bmc on", "dpu on", "compute on"}
	for _, tc := range []struct {
		fail  string
		steps int
	}{{"", 6}, {"dpu off", 3}, {"dpu_bmc on", 4}, {"dpu on", 5}} {
		board := &testBoard{fail: tc.fail}
		err := setBoardPower(t.Context(), board, railOff)
		if err == nil {
			err = setBoardPower(t.Context(), board, railOn)
		}
		if (err != nil) != (tc.fail != "") || !slices.Equal(board.actions, actions[:tc.steps]) {
			t.Errorf("failure %q: %v, %v", tc.fail, board.actions, err)
		}
	}
}
func TestRegisterAcceptsOnlyAlignedLevelRequests(t *testing.T) {
	r := boardRegister{request: make(chan uint32, 1)}
	r.write(4, 1, 4)
	r.write(0, 1, 1)
	r.write(0, 3, 4)
	if len(r.request) != 0 {
		t.Fatal("invalid request queued")
	}
	r.write(0, 1, 4)
	r.write(0, 2, 4)
	if r.read(0, 4) != uint64(railBusy) || len(r.request) != 1 || <-r.request != railOff {
		t.Fatal("expected only pending off request")
	}
}
