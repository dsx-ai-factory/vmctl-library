// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package bootstream

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestIndexBootPreservesConfigurationAndRejectsBinaryTail(t *testing.T) {
	raw := fixture(t)
	config := []byte("# unchanged guest configuration\nNAME='résumé'\nTOKEN='$(not-run-on-host)'\n")
	for padding := 0; padding < 8; padding++ {
		stream := append(append(append([]byte(nil), raw...), config...), make([]byte, padding)...)
		images, got, err := IndexBoot(t.Context(), bytes.NewReader(stream), int64(len(stream)), Limits{Bytes: 2 << 20, Images: 8})
		if err != nil || len(images) != 2 || !bytes.Equal(got, config) {
			t.Fatalf("padding=%d images=%d config=%q error=%v", padding, len(images), got, err)
		}
		if _, err := Index(t.Context(), bytes.NewReader(stream), int64(len(stream)), Limits{Bytes: 2 << 20, Images: 8}); err == nil {
			t.Fatal("strict index accepted trailing text")
		}
	}
	for name, tail := range map[string][]byte{"binary": {0xfd, '7', 'z', 'X', 'Z', 0}, "nul": {'a', 0, 'b'}, "padding": append([]byte("cfg"), make([]byte, 8)...), "invalid utf8": {0xff}, "empty": make([]byte, 3), "oversize": bytes.Repeat([]byte("a"), MaxConfig+8)} {
		t.Run(name, func(t *testing.T) {
			stream := append(append([]byte(nil), raw...), tail...)
			if _, _, err := IndexBoot(t.Context(), bytes.NewReader(stream), int64(len(stream)), Limits{Bytes: 2 << 20, Images: 8}); err == nil {
				t.Fatal("accepted invalid tail")
			}
		})
	}
	broken := append([]byte(nil), raw...)
	broken[24] ^= 1
	broken = append(broken, config...)
	if _, _, err := IndexBoot(t.Context(), bytes.NewReader(broken), int64(len(broken)), Limits{Bytes: 2 << 20, Images: 8}); !errors.Is(err, ErrChecksum) {
		t.Fatalf("config hid corrupted BFB: %v", err)
	}
	images, got, err := IndexBoot(t.Context(), bytes.NewReader(raw), int64(len(raw)), Limits{Bytes: 2 << 20, Images: 8})
	if err != nil || len(images) != 2 || got != nil {
		t.Fatalf("plain BFB: %v %q %v", images, got, err)
	}
}

func TestValidateConfig(t *testing.T) {
	for name, config := range map[string][]byte{"absent": nil, "text": []byte("# comment\r\n\tNAME='résumé'\n"), "largest": bytes.Repeat([]byte("a"), MaxConfig)} {
		if err := ValidateConfig(config); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	secret := "guest-only-text"
	for name, tc := range map[string]struct {
		config []byte
		cause  error
	}{
		"oversize":     {bytes.Repeat([]byte("a"), MaxConfig+1), ErrLimit},
		"invalid utf8": {[]byte(secret + "\xff"), ErrFormat},
		"nul":          {[]byte(secret + "\x00"), ErrFormat},
		"escape":       {[]byte(secret + "\x1b[0m"), ErrFormat},
		"delete":       {[]byte(secret + "\x7f"), ErrFormat},
	} {
		err := ValidateConfig(tc.config)
		if !errors.Is(err, tc.cause) {
			t.Fatalf("%s: %v", name, err)
		}
		if strings.Contains(err.Error(), secret) {
			t.Fatalf("%s: diagnostic repeats the configuration", name)
		}
	}
}
