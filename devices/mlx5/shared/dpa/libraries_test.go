// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import (
	"encoding/binary"
	"testing"
	"testing/fstest"
)

func TestProvisionedLibrarySnapshot(t *testing.T) {
	raw := minimalImage()
	binary.LittleEndian.PutUint16(raw[16:], 3)
	files := fstest.MapFS{"dpa/libtest.so": {Data: raw}}
	libs, err := ReadLibraries(files, []string{"libtest.so"})
	if err != nil {
		t.Fatal(err)
	}
	raw[128] = 0
	if libs["libtest.so"][128] != 0x67 {
		t.Fatal("snapshot aliases input")
	}
	for _, names := range [][]string{{"../libtest.so"}, {"/libtest.so"}, {"."}, {"libtest.so", "libtest.so"}, {"missing.so"}, {""}} {
		if _, err := ReadLibraries(files, names); err == nil {
			t.Fatal("accepted", names)
		}
	}
	binary.LittleEndian.PutUint16(raw[18:], 183)
	if _, err := SnapshotLibraries(map[string][]byte{"libtest.so": raw}); err == nil {
		t.Fatal("accepted host architecture")
	}
	if _, err := ReadLibraries(fstest.MapFS{"dpa/large.so": {Data: make([]byte, maxImageFile+1)}}, []string{"large.so"}); err != ErrLimit {
		t.Fatal(err)
	}
}
