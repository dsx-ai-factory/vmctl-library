#!/usr/bin/env python3
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
"""Exercise preparation and cleanup dispatch against a customer-fetched golan.c."""

import importlib.util
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest

DIRECTORY = Path(__file__).resolve().parent
spec = importlib.util.spec_from_file_location("prepare_driver", DIRECTORY / "prepare-driver.py")
prepare_driver = importlib.util.module_from_spec(spec)
spec.loader.exec_module(prepare_driver)


class PreparationTests(unittest.TestCase):
    def test_rejects_unexpected_revision(self):
        with self.assertRaisesRegex(ValueError, "expected source SHA-256"):
            prepare_driver.prepare(b"unexpected upstream revision")

    def test_dispatch_regression(self):
        original = SOURCE.read_bytes()
        with tempfile.TemporaryDirectory() as directory:
            driver = Path(directory) / "golan.c"
            driver.write_bytes(original)
            command = [sys.executable, str(DIRECTORY / "test-driver-dispatch.py"), str(driver)]
            # The pinned upstream cleanup re-queries capabilities and fails.
            before = subprocess.run(command, capture_output=True, text=True)
            self.assertNotEqual(before.returncode, 0, "upstream regression must reproduce")
            self.assertIn("Assertion", before.stderr)
            driver.write_bytes(prepare_driver.prepare(original))
            after = subprocess.run(command, capture_output=True, text=True)
            self.assertEqual(after.returncode, 0, after.stderr)
            self.assertIn("PASS: per-device cleanup", after.stdout)

    def test_dma_and_capability_regressions(self):
        for name in ("test-command-address.py", "test-capability-byteorder.py"):
            with self.subTest(check=name), tempfile.TemporaryDirectory() as directory:
                driver = Path(directory) / "golan.c"
                # Compile customer-fetched code; never retain its body here.
                driver.with_name("CIB_PRM.h").write_bytes(
                    SOURCE.with_name("CIB_PRM.h").read_bytes())
                driver.write_bytes(SOURCE.read_bytes())
                command = [sys.executable, str(DIRECTORY / name), str(driver)]
                before = subprocess.run(command, capture_output=True, text=True)
                self.assertNotEqual(before.returncode, 0, "upstream regression must reproduce")
                self.assertIn("Assertion", before.stderr)
                driver.write_bytes(prepare_driver.prepare(SOURCE.read_bytes()))
                after = subprocess.run(command, capture_output=True, text=True)
                self.assertEqual(after.returncode, 0, after.stderr)
                self.assertIn("PASS:", after.stdout)

    def test_bf4_registration_preserves_existing_devices(self):
        import re
        original = SOURCE.read_bytes()
        prepared = prepare_driver.prepare(original).decode()
        pattern = r"PCI_ROM\s*\(\s*(0x[0-9a-f]+)\s*,\s*(0x[0-9a-f]+)"
        before = re.findall(pattern, original.decode())
        after = re.findall(pattern, prepared)
        self.assertEqual(after, before + [("0x15b3", "0xa2df")])

    def test_rejects_repeat_application(self):
        prepared = prepare_driver.prepare(SOURCE.read_bytes())
        with self.assertRaisesRegex(ValueError, "expected source SHA-256"):
            prepare_driver.prepare(prepared)


if __name__ == "__main__":
    if len(sys.argv) != 2:
        sys.exit("usage: test-prepare-driver.py /path/to/downloaded/golan.c")
    SOURCE = Path(sys.argv.pop())
    unittest.main()
