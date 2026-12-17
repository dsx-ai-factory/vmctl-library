#!/usr/bin/env python3
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
"""Keep device modules on the public NVIDIA namespace and pinned Core source."""
from pathlib import Path
import re
import unittest


class ModulePathTests(unittest.TestCase):
    def test_device_modules_use_public_namespace(self):
        root = Path(__file__).resolve().parents[1]
        manifests = sorted((root / "devices").rglob("go.mod"))
        self.assertTrue(manifests, "expected device module manifests")
        for manifest in manifests:
            with self.subTest(module=manifest.relative_to(root)):
                declaration = re.search(r"^module\s+(\S+)", manifest.read_text(), re.M)
                self.assertIsNotNone(declaration)
                # Device modules retain the Core prefix until their direct
                # Core internal-package dependencies have public replacements.
                relative = manifest.parent.relative_to(root).as_posix()
                if relative == "devices/mlx5/docaflow":
                    relative = "devices/docaflow"
                expected = "github.com/NVIDIA/vmctl/" + relative
                self.assertEqual(declaration.group(1), expected)

    def test_core_replacements_resolve_to_pinned_submodule(self):
        root = Path(__file__).resolve().parents[1]
        for manifest in sorted((root / "devices").rglob("go.mod")):
            with self.subTest(module=manifest.relative_to(root)):
                replacement = re.search(r"github.com/NVIDIA/vmctl\s+=>\s+(\S+)", manifest.read_text())
                self.assertIsNotNone(replacement)
                self.assertEqual((manifest.parent / replacement.group(1)).resolve(), root / "deps/vmctl")


if __name__ == "__main__":
    unittest.main()
