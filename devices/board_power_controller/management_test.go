// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package main

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"testing"

	"github.com/NVIDIA/vmctl/internal/diagnostic"
	"github.com/NVIDIA/vmctl/pkg/device"
)

type testBoard struct {
	device.VMD
	bound   []string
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
func (p testRail) State(context.Context) (device.ChipState, error) {
	ports := p.board.bound
	if ports == nil {
		ports = legacyPorts
	}
	if !slices.Contains(ports, p.port) {
		return device.ChipState{}, &diagnostic.Error{Code: diagnostic.CodePermission, Summary: "unbound"}
	}
	return device.ChipState{Power: "off"}, nil
}

func TestInvalidBoardWiringHasNoPowerSideEffects(t *testing.T) {
	for _, bound := range [][]string{{"host1"}, {"host1", "host2", "compute"}} {
		board := &testBoard{bound: bound}
		if _, err := applyRequest(t.Context(), board, boardCycle, hostPorts[:2]); err == nil || len(board.actions) != 0 {
			t.Fatalf("bindings %v: actions %v, error %v", bound, board.actions, err)
		}
	}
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
		err := setBoardPower(t.Context(), board, railOff, legacyPorts)
		if err == nil {
			err = setBoardPower(t.Context(), board, railOn, legacyPorts)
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

func TestOrderedHosts(t *testing.T) {
	for n := 1; n <= 8; n++ {
		ports, err := powerPorts(strconv.Itoa(n), true)
		if err != nil {
			t.Fatal(err)
		}
		board := &testBoard{}
		var want []string
		for i := n; i >= 1; i-- {
			want = append(want, "host"+strconv.Itoa(i)+" off")
		}
		for i := 1; i <= n; i++ {
			want = append(want, "host"+strconv.Itoa(i)+" on")
		}
		for _, level := range []uint32{railOff, railOn} {
			if err := setBoardPower(t.Context(), board, level, ports); err != nil {
				t.Fatal(err)
			}
		}
		if !slices.Equal(board.actions, want) {
			t.Fatalf("count %d: %v", n, board.actions)
		}
	}
	for _, bad := range []string{"", "0", "9", "x"} {
		if _, err := powerPorts(bad, true); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestCycleRestoresPowerAfterPartialOff(t *testing.T) {
	board := &testBoard{fail: "dpu off"}
	status, err := applyRequest(t.Context(), board, boardCycle, legacyPorts)
	want := []string{"compute off", "dpu off", "dpu_bmc off", "dpu_bmc on", "dpu on", "compute on"}
	if err == nil || status != cycleFailedHostBooted || !slices.Equal(board.actions, want) {
		t.Fatalf("partial cycle: %v, %v", board.actions, err)
	}
}

func TestCycleDoesNotReportHostBootWhenHostPowerFails(t *testing.T) {
	for _, failure := range []string{"compute off", "compute on", "dpu on"} {
		status, err := applyRequest(t.Context(), &testBoard{fail: failure}, boardCycle, legacyPorts)
		if err == nil || status == cycleFailedHostBooted {
			t.Errorf("%s: status %d, error %v", failure, status, err)
		}
	}
}

func TestRestartPreparesDependenciesOnly(t *testing.T) {
	board := &testBoard{}
	_, err := applyRequest(t.Context(), board, prepareHostReset, legacyPorts)
	if err != nil || !slices.Equal(board.actions, []string{"dpu_bmc on", "dpu on"}) {
		t.Fatalf("reset preparation: %v, %v", board.actions, err)
	}
}

func TestLevelRequestRechecksRailsAfterPriorAcknowledgement(t *testing.T) {
	for _, level := range []uint32{railOff, railOn} {
		r := boardRegister{status: level, request: make(chan uint32, 1)}
		r.write(0, uint64(level), 4)
		if r.read(0, 4) != uint64(railBusy) || len(r.request) != 1 || <-r.request != level {
			t.Fatalf("level %d was suppressed by an earlier acknowledgement", level)
		}
	}
}
