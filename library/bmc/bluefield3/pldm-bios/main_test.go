// SPDX-License-Identifier: MIT
// Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSelections(t *testing.T) {
	for i := byte(0); i < 4; i++ {
		got, err := bitsFor(selections(i), 0)
		if got != i || err != nil {
			t.Fatal(i, got, err)
		}
	}
	if _, err := bitsFor(map[string]string{"InternalCPUModel": "unknown"}, 0); err == nil {
		t.Fatal("accepted invalid enum")
	}
	v, err := bitsFor(map[string]string{"InternalCPUModel": "Separated"}, 1)
	if v != 3 || err != nil {
		t.Fatal("partial patch", v, err)
	}
}

func TestReconcilePending(t *testing.T) {
	for _, tc := range []struct {
		name, device, pending, want string
		adapter                     adapter
	}{
		{"offline edit preserves staged mode", "1 0 2 1", `{"HostPrivilegeLevel":[0,{"type":"s","data":"Privileged"}]}`, "stage 3\n", adapter{}},
		{"new edit during boot", "1 1 1 1", `{"InternalCPUModel":[0,{"type":"s","data":"Separated"}]}`, "stage 3\n", adapter{initialized: true}},
		{"restore staged", "1 0 1 1", "{}", "pending 1\n", adapter{}},
		{"clear applied", "1 1 1 1", `{"HostPrivilegeLevel":[0,{"type":"s","data":"Privileged"}]}`, "pending 0\n", adapter{initialized: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			logPath := filepath.Join(dir, "calls")
			t.Setenv("PATH", dir)
			t.Setenv("CALLS", logPath)
			t.Setenv("DEVICE", tc.device)
			t.Setenv("PENDING", tc.pending)
			for name, body := range map[string]string{
				"i2ctransfer": `case "$3" in r4@0x52) echo "$DEVICE";; w2@0x52) echo "stage $5" >>"$CALLS";; *) exit 2;; esac`,
				"busctl":      `case "$*" in *get-property*PendingAttributes) echo "{\"data\":$PENDING}";; *get-property*BaseBIOSTable) echo '{"data":{}}';; *set-property*PendingAttributes*) echo "pending $7" >>"$CALLS";; *set-property*BaseBIOSTable*) exit 0;; *) exit 2;; esac`,
			} {
				if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body+"\n"), 0755); err != nil {
					t.Fatal(err)
				}
			}
			if err := tc.adapter.reconcile(); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(logPath)
			if err != nil || string(data) != tc.want {
				t.Fatalf("calls=%q want=%q error=%v", data, tc.want, err)
			}
		})
	}
}

func TestReconcilePreservesEditDuringBaseRefresh(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	t.Setenv("STATE", dir)
	for name, body := range map[string]string{
		"i2ctransfer": `case "$3" in
  r4@0x52) echo "1 1 1 1" ;;
  w2@0x52) echo "$5" > "$STATE/staged" ;;
  *) exit 2 ;;
esac`,
		"busctl": `case "$*" in
  *get-property*BaseBIOSTable) echo '{"data":{}}' ;;
  *get-property*PendingAttributes)
    if [ -f "$STATE/edited" ]; then
      echo '{"data":{"InternalCPUModel":[0,{"type":"s","data":"Separated"}]}}'
    else
      echo '{"data":{"HostPrivilegeLevel":[0,{"type":"s","data":"Privileged"}]}}'
    fi ;;
  *set-property*BaseBIOSTable*) : > "$STATE/edited" ;;
  *set-property*PendingAttributes*) exit 3 ;;
  *) exit 2 ;;
esac`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body+"\n"), 0755); err != nil {
			t.Fatal(err)
		}
	}
	var a adapter
	for range 2 {
		if err := a.reconcile(); err != nil {
			t.Fatal(err)
		}
	}
	if data, err := os.ReadFile(filepath.Join(dir, "staged")); err != nil || string(data) != "3\n" {
		t.Fatalf("staged=%q error=%v", data, err)
	}
}
