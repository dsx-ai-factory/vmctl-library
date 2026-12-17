// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package main

import "testing"

type introspectionParameters map[string]string

func (p introspectionParameters) Parameter(name string) (string, bool) {
	v, ok := p[name]
	return v, ok
}

func TestHostIntrospectionRequiresExplicitOptIn(t *testing.T) {
	for _, tc := range []struct {
		value                  string
		present, want, invalid bool
	}{
		{present: false}, {value: "false", present: true}, {value: "true", present: true, want: true},
		{value: "", present: true, invalid: true}, {value: "yes", present: true, invalid: true},
	} {
		p := introspectionParameters{}
		if tc.present {
			p["host_introspection"] = tc.value
		}
		got, err := hostIntrospectionParameter(p)
		if (err != nil) != tc.invalid || got != tc.want {
			t.Fatalf("%+v: %v %v", tc, got, err)
		}
	}
}
