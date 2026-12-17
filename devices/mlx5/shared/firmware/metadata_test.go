// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package firmware

import "testing"

func TestReleaseMetadataMatchesSelectedIdentity(t *testing.T) {
	entries, err := ParseReleaseMetadata(`[{"psid":"MT_0000001774","version":"82.48.1886","release_date":"2026-08-03"}]`)
	if err != nil {
		t.Fatal(err)
	}
	if got := BuildDate(entries, "MT_0000001774", "82.48.1886"); got != 0x20260803 {
		t.Fatalf("date=%08x", got)
	}
	for _, id := range [][2]string{{"other", "82.48.1886"}, {"MT_0000001774", "0.0.0"}, {"MT_0000001774", "82.48.1887"}} {
		if got := BuildDate(entries, id[0], id[1]); got != 0 {
			t.Fatalf("unmatched release has date %08x", got)
		}
	}
}
func TestReleaseMetadataRejectsMalformedInput(t *testing.T) {
	for _, s := range []string{`[] []`, `[{"psid":"p","version":"1","release_date":"2026-02-30"}]`, `[{"psid":"p","version":"1","release_date":"2026-08-03","unknown":true}]`, `[{"psid":"p","version":"1","release_date":"2026-08-03"},{"psid":"p","version":"1","release_date":"2026-08-03"}]`} {
		if _, err := ParseReleaseMetadata(s); err == nil {
			t.Fatalf("accepted %s", s)
		}
	}
}
