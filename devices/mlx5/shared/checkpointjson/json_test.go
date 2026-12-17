// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package checkpointjson

import "testing"

func TestDecodeValidatesEnvelope(t *testing.T) {
	for _, tc := range []struct {
		input, want string
		limit       int
	}{
		{`{"Value":7}`, "", 64},
		{`{}`, "checkpoint is missing field Value", 64},
		{`{"Value":7} {}`, "expected one checkpoint JSON value", 64},
		{`{"Value":7,"Other":8}`, `json: unknown field "Other"`, 64},
		{`{"Value":7}`, "checkpoint component exceeds 2 bytes: got 11", 2},
		{`{"Value":7}`, "invalid checkpoint decode limit 0", 0},
	} {
		var value struct{ Value int }
		err := DecodeBounded([]byte(tc.input), &value, tc.limit)
		if tc.want == "" {
			if err != nil || value.Value != 7 {
				t.Fatalf("%q: %v", tc.input, err)
			}
			continue
		}
		if err == nil || err.Error() != tc.want {
			t.Fatalf("%q: got %v; want %s", tc.input, err, tc.want)
		}
	}
}
