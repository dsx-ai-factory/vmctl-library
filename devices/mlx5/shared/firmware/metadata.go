// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package firmware

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"
)

// ReleaseMetadata describes an explicitly supplied image release. It is only
// applicable when both the selected PSID and version match. It does not grant
// authority to install an image or imply that its payload executes.
type ReleaseMetadata struct {
	PSID        string `json:"psid"`
	Version     string `json:"version"`
	ReleaseDate string `json:"release_date"`
}

func ParseReleaseMetadata(value string) ([]ReleaseMetadata, error) {
	var entries []ReleaseMetadata
	d := json.NewDecoder(strings.NewReader(value))
	d.DisallowUnknownFields()
	if err := d.Decode(&entries); err != nil {
		return nil, err
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return nil, fmt.Errorf("firmware inventory requires one JSON array")
	}
	if len(entries) > 16 {
		return nil, fmt.Errorf("firmware inventory exceeds 16 releases")
	}
	seen := map[string]bool{}
	for _, e := range entries {
		key := e.PSID + "/" + e.Version
		if len(e.PSID) == 0 || len(e.PSID) > 16 || e.Version == "" || seen[key] {
			return nil, fmt.Errorf("invalid or duplicate firmware inventory identity %q", key)
		}
		if _, err := time.Parse("2006-01-02", e.ReleaseDate); err != nil {
			return nil, fmt.Errorf("invalid firmware release date: %w", err)
		}
		seen[key] = true
	}
	return entries, nil
}

// BuildDate returns the MCQI BCD date only for an exact release match.
func BuildDate(entries []ReleaseMetadata, psid, version string) uint32 {
	for _, e := range entries {
		if e.PSID != psid || e.Version != version {
			continue
		}
		date, err := time.Parse("2006-01-02", e.ReleaseDate)
		if err != nil {
			return 0
		}
		var bcd uint32
		for _, c := range date.Format("20060102") {
			bcd = (bcd << 4) | uint32(c-'0')
		}
		return bcd
	}
	return 0
}
