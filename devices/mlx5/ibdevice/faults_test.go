// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package ibdevice

import (
	"errors"
	"strconv"
	"testing"
)

func TestFaultAttachmentParameters(t *testing.T) {
	parameter := func(values map[string]string) func(string) (string, bool) {
		return func(key string) (string, bool) { v, ok := values[key]; return v, ok }
	}
	c, err := faultParameters("b", parameter(map[string]string{"fault_mode": "drop", "fault_target": "rc-request"}))
	if err != nil || c.Mode != "drop" || c.Target != "rc-request" || c.Count != 1 || c.Skip != 0 || c.Port != "b" {
		t.Fatalf("defaults %+v %v", c, err)
	}
	c, err = faultParameters("a", parameter(map[string]string{"fault_mode": "reorder", "fault_target": "rc-read-response", "fault_count": "2", "fault_skip": "40", "fault_port": "a"}))
	if err != nil || c.Count != 2 || c.Skip != 40 || c.Port != "a" {
		t.Fatalf("explicit values %+v %v", c, err)
	}
	if _, err := faultParameters("b", parameter(map[string]string{"fault_mode": "drop", "fault_port": "both"})); err == nil {
		t.Fatal("accepted unsupported fault port")
	}
	for _, values := range []map[string]string{{"fault_count": "1"}, {"fault_mode": "off", "fault_target": "ud"}, {"fault_mode": "drop", "fault_count": "-1"}, {"fault_mode": "drop", "fault_skip": "4294967296"}} {
		if _, err := faultParameters("b", parameter(values)); err == nil {
			t.Fatalf("accepted invalid parameters %v", values)
		}
	}
	_, err = faultParameters("b", parameter(map[string]string{"fault_mode": "drop", "fault_count": "not-a-number"}))
	var syntax *strconv.NumError
	if !errors.As(err, &syntax) {
		t.Fatalf("numeric parameter cause lost: %v", err)
	}
}
