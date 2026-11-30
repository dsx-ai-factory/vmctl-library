// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package optionrom

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"testing"
	"testing/fstest"
)

func TestGeneratedARM64ROM(t *testing.T) {
	for _, deviceID := range []uint16{0xa2dc, 0xa2df} {
		t.Run(fmt.Sprintf("15b3%04x", deviceID), func(t *testing.T) { testGeneratedARM64ROM(t, deviceID) })
	}
}

func testGeneratedARM64ROM(t *testing.T, deviceID uint16) {
	directory := fmt.Sprintf("rom/15b3%04x/", deviceID)
	image, err := files.ReadFile(directory + fmt.Sprintf("15b3%04x.efirom", deviceID))
	if errors.Is(err, fs.ErrNotExist) {
		t.Skip("build the generated ARM64 ROM with cmd/mlx5-device-uefi/build-rom.sh to validate the image")
	}
	if err != nil {
		t.Fatal(err)
	}
	if len(image) < 512 || len(image)%512 != 0 {
		t.Fatalf("invalid ROM size: %d", len(image))
	}
	word := func(offset int) uint16 { return binary.LittleEndian.Uint16(image[offset:]) }
	if word(0) != 0xaa55 || binary.LittleEndian.Uint32(image[4:]) != 0xef1 || word(10) != 0xaa64 {
		t.Fatal("ROM must contain an ARM64 EFI driver")
	}
	pcir := int(word(24))
	if pcir+24 > len(image) || string(image[pcir:pcir+4]) != "PCIR" || word(pcir+4) != 0x15b3 || word(pcir+6) != deviceID || image[pcir+20] != 3 {
		t.Fatal("ROM must target the mlx5 PCI function with EFI code")
	}
	provenance, err := files.ReadFile(directory + "SOURCE.json")
	if err != nil {
		t.Fatal(err)
	}
	var source struct {
		SHA  string `json:"rom_sha256"`
		Size int    `json:"rom_bytes"`
	}
	if err := json.Unmarshal(provenance, &source); err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(image)
	if source.Size != len(image) || source.SHA != hex.EncodeToString(digest[:]) {
		t.Fatal("ROM does not match its provenance")
	}
	if _, err := files.ReadFile(directory + "COPYING.ipxe"); err != nil {
		t.Fatal(err)
	}
}

func TestMissingROMDiagnostic(t *testing.T) {
	_, err := load(fstest.MapFS{}, 0xa2df)
	want := "mlx5 family UEFI ROM is unavailable\n  hint: run devices/mlx5/cmd/mlx5-device-uefi/build-rom.sh 15b3a2df before building the device"
	if err == nil || err.Error() != want {
		t.Fatalf("error=%v; want %s", err, want)
	}
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("missing-file cause was lost")
	}
}
