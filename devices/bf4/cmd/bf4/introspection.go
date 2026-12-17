// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package main

import "github.com/NVIDIA/vmctl/internal/diagnostic"

func hostIntrospectionParameter(s interface{ Parameter(string) (string, bool) }) (bool, error) {
	value, present := s.Parameter("host_introspection")
	if !present {
		return false, nil
	}
	if value != "true" && value != "false" {
		return false, &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "BF4 host_introspection requires true or false"}
	}
	return value == "true", nil
}
