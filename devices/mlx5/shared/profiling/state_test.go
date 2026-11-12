// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package profiling

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/statistics"
	"net/http"
	"testing"
	"time"
)

func TestStateHTTPEventLoopAndLifetime(t *testing.T) {
	lease, keeper := acquire(t), acquire(t)
	lease.Observe("ecpf", &statistics.Collection{})
	wake := make(chan struct{}, 1)
	reader := NewStateReader(func(limit int) any { return map[string]int{"limit": limit} })
	reader.SetNotify(func() { wake <- struct{}{} })
	lease.ObserveState(reader)
	lease.server.statsMu.Lock()
	id := lease.server.statistics[lease].ID
	lease.server.statsMu.Unlock()
	client := &http.Client{Timeout: 3 * time.Second}
	url := fmt.Sprintf("%s/debug/mlx5/state?id=%d", keeper.URL(), id)
	done := make(chan error, 1)
	go func() {
		resp, err := client.Get(url + "&limit=7")
		if err != nil {
			done <- err
			return
		}
		defer resp.Body.Close()
		var state map[string]int
		err = json.NewDecoder(resp.Body).Decode(&state)
		if resp.StatusCode != 200 || state["limit"] != 7 {
			err = fmt.Errorf("response status=%d state=%v", resp.StatusCode, state)
		}
		done <- err
	}()
	select {
	case <-wake:
	case <-time.After(time.Second):
		t.Fatal("snapshot did not wake event loop")
	}
	select {
	case err := <-done:
		t.Fatalf("request completed before event loop: %v", err)
	default:
	}
	reader.Poll()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	for _, suffix := range []string{"&limit=0", "&limit=2049"} {
		resp, err := client.Get(url + suffix)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != 400 {
			t.Fatal(resp.Status)
		}
	}
	if err := lease.Close(); err != nil {
		t.Fatal(err)
	}
	resp, err := client.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 404 {
		t.Fatal(resp.Status)
	}
}

func TestStateCanceledRequestDoesNotSnapshot(t *testing.T) {
	reader := NewStateReader(func(int) any { t.Error("canceled request accessed model"); return nil })
	reader.SetNotify(func() {})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := reader.read(ctx, 1)
	if err == nil {
		t.Fatal("cancellation ignored")
	}
	reader.Poll()
}

func TestStateOptIn(t *testing.T) {
	for _, tc := range []struct {
		value                                string
		present, profiling, enabled, invalid bool
	}{
		{"", false, false, false, false}, {"", false, true, false, false}, {"false", true, true, false, false}, {"true", true, true, true, false}, {"true", true, false, false, true}, {"yes", true, true, false, true},
	} {
		enabled, err := StateEnabled(tc.value, tc.present, tc.profiling)
		if enabled != tc.enabled || (err != nil) != tc.invalid {
			t.Fatalf("%+v: enabled=%v err=%v", tc, enabled, err)
		}
	}
	var disabled *StateReader
	disabled.SetNotify(func() { t.Fatal("disabled state reader notified") })
	disabled.Poll()
	lease := acquire(t)
	lease.Observe("disabled", &statistics.Collection{})
	lease.ObserveState(disabled)
	lease.server.statsMu.Lock()
	id := lease.server.statistics[lease].ID
	lease.server.statsMu.Unlock()
	resp, err := http.Get(fmt.Sprintf("%s/debug/mlx5/state?id=%d", lease.URL(), id))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 404 {
		t.Fatalf("disabled state exposed: %s", resp.Status)
	}
}
