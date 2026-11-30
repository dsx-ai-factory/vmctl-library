#!/usr/bin/env python3
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
"""Keep ordinary discovery working without the retired guest GPU stack."""
import hashlib
import importlib.util
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

SOURCE = Path(__file__).resolve().parents[2] / "build/boot-artifacts/prepare-scout.py"
SPEC = importlib.util.spec_from_file_location("prepare_scout", SOURCE)
PREPARE = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(PREPARE)


class ScoutImageTests(unittest.TestCase):
    def test_omits_gpu_enablement_and_retains_discovery_checks(self):
        # Original synthetic input: line positions exercise the transformation
        # without committing implementation source from the upstream image.
        lines = [f"# synthetic line {index}\n" for index in range(155)]
        for index in [13, 14, *range(19, 29), 82, 83,
                      *range(103, 106), *range(116, 119), *range(127, 135)]:
            lines[index] = "retired-gpu-enablement\n"
        lines[76] = "dpkg -i /build-output/forge-scout.deb\n"
        lines[77] = "systemctl enable forge-scout\n"
        lines[102] = "for bin in /opt/forge/forge-scout \\\n"
        lines[115] = lines[102]
        lines[137] = "for mod in retired-gpu-module mlx5_ib.ko.zst\n"
        lines[149] = "test -d /usr/src/linux-headers-current\n"
        original = "".join(lines).encode()
        _, edits = PREPARE.EDITS["mkosi.postinst.chroot"]
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            source = root / "mkosi.postinst.chroot"
            source.write_bytes(original)
            with patch.dict(PREPARE.EDITS, {source.name: (hashlib.sha256(original).hexdigest(), edits)}):
                PREPARE.prepare(root)
            result = source.read_text()
            self.assertNotIn("retired-gpu", result)
            self.assertIn('NV_PACKAGES="mft"', result)
            self.assertIn("dpkg -i /build-output/forge-scout.deb", result)
            self.assertIn("systemctl enable forge-scout", result)
            self.assertIn("systemctl enable systemd-networkd systemd-resolved", result)
            self.assertIn("for mod in mlx5_ib.ko.zst", result)
            self.assertIn("test -d /usr/src/linux-headers-current", result)
            self.assertIn("for bin in /opt/forge/forge-scout\n", result)
            self.assertNotIn("VMCTL_GPU", result)

    def test_unrecognized_input_is_unchanged(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            source = root / "mkosi.postinst.chroot"
            source.write_text("unrecognized input\n")
            with self.assertRaisesRegex(ValueError, "unsupported upstream source"):
                PREPARE.prepare(root)
            self.assertEqual(source.read_text(), "unrecognized input\n")

    def test_architecture_variants_use_the_same_transformation(self):
        other = SOURCE.parents[3] / "lab-arm64/build/boot-artifacts/prepare-scout.py"
        self.assertEqual(SOURCE.read_bytes(), other.read_bytes())


if __name__ == "__main__":
    unittest.main()
