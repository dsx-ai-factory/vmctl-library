// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import (
	"errors"
	"testing"
)

func TestPCCEventsOwnershipFailureAndRetirement(t *testing.T) {
	e, err := NewPCCEvents(1, 2, 2)
	if err != nil {
		t.Fatal(err)
	}
	failure := errors.New("CQ full")
	if err := e.Publish(7, 100, func() error { return failure }); err != failure || e.Pending() != 0 {
		t.Fatal("failed publication retained token", err)
	}
	published := 0
	publish := func() error { published++; return nil }
	if err := e.Publish(7, 100, publish); err != nil {
		t.Fatal(err)
	}
	if err := e.Publish(7, 200, publish); err != ErrBusy || published != 1 {
		t.Fatal("token alias", err)
	}
	applied := 0
	apply := func(flow uint64, u CongestionUpdate) error {
		if flow != 100 || u.Token != 7 {
			t.Fatal(flow, u)
		}
		applied++
		return nil
	}
	update := CongestionUpdate{Token: 7, ReciprocalRate: 8192}
	if err := e.Apply(2, 2, update, apply); err != ErrPermission {
		t.Fatal(err)
	}
	if err := e.Apply(1, 3, update, apply); err != ErrPermission || applied != 0 {
		t.Fatal(err)
	}
	if err := e.Apply(1, 2, update, func(uint64, CongestionUpdate) error { return failure }); err != failure || e.Pending() != 1 {
		t.Fatal("failed rate consumed token", err)
	}
	if err := e.Apply(1, 2, update, apply); err != nil || applied != 1 || e.Pending() != 0 {
		t.Fatal(err)
	}
	if err := e.Apply(1, 2, update, apply); err != ErrPermission || applied != 1 {
		t.Fatal("duplicate applied", err)
	}
	if err := e.Publish(8, 100, publish); err != nil {
		t.Fatal(err)
	}
	if err := e.Publish(9, 200, publish); err != nil {
		t.Fatal(err)
	}
	if err := e.Publish(10, 300, publish); err != ErrLimit {
		t.Fatal(err)
	}
	e.RemoveFlow(100)
	if e.Pending() != 1 {
		t.Fatal(e.Pending())
	}
	update.Token = 8
	if err := e.Apply(1, 2, update, apply); err != ErrPermission {
		t.Fatal("destroyed flow accepted", err)
	}
	e.Close()
	update.Token = 9
	if err := e.Apply(1, 2, update, apply); err != ErrClosed || e.Pending() != 0 {
		t.Fatal(err)
	}
	if err := e.Publish(7, 100, publish); err != ErrClosed {
		t.Fatal(err)
	}
}

func TestPCCNextTokenPublicationRetryAndWrap(t *testing.T) {
	e, err := NewPCCEvents(1, 2, 3)
	if err != nil {
		t.Fatal(err)
	}
	e.nextToken = 65535
	if err := e.Publish(65535, 1, func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	failure := errors.New("full")
	if _, err := e.PublishNext(2, func(token uint16) error {
		if token != 0 {
			t.Fatal(token)
		}
		return failure
	}); err != failure || e.Pending() != 1 {
		t.Fatal(err)
	}
	token, err := e.PublishNext(2, func(token uint16) error { return nil })
	if err != nil || token != 0 || e.Pending() != 2 {
		t.Fatal(token, err)
	}
	token, err = e.PublishNext(3, func(token uint16) error { return nil })
	if err != nil || token != 1 {
		t.Fatal(token, err)
	}
	if _, err := e.PublishNext(4, func(uint16) error { t.Fatal("published past limit"); return nil }); err != ErrLimit {
		t.Fatal(err)
	}
}
