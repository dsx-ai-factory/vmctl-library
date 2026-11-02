# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
# SPDX-License-Identifier: Apache-2.0
"""Check resolved Go dependencies across device module boundaries."""
from pathlib import Path
import subprocess
import unittest

ROOT = Path(__file__).resolve().parents[1]
PREFIX = "github.com/nvidia-dev/vmctl/"


def dependencies(module):
    return set(subprocess.check_output(
        ["go", "list", "-deps", "./..."], cwd=ROOT / module,
        text=True).splitlines())


class DependencyTests(unittest.TestCase):
    def test_bf3_uses_shared_protocol_without_legacy_model(self):
        deps = dependencies("devices/bf3")
        for package in ("protocol", "command", "dma", "queue", "ethernet"):
            self.assertIn(PREFIX + "shared/mlx5/" + package, deps)
        self.assertFalse(any(d == PREFIX + "devices/mlx5" or
                             d.startswith(PREFIX + "devices/mlx5/") for d in deps))

    def test_connectx9_uses_shared_without_bf3_or_legacy(self):
        deps = dependencies("devices/connectx9")
        for package in ("protocol", "command", "dma", "queue", "ethernet"):
            self.assertIn(PREFIX + "shared/mlx5/" + package, deps)
        self.assertIn(PREFIX + "shared/mlx5/roce", deps)
        self.assertIn(PREFIX + "shared/mlx5/rc", deps)
        self.assertFalse(any(d.startswith(PREFIX + "devices/bf3") or
                             d.startswith(PREFIX + "devices/mlx5") for d in deps))

    def test_legacy_and_gpu_do_not_use_new_shared_library(self):
        for module in ("devices/mlx5", "devices/nvidia_gpu"):
            with self.subTest(module=module):
                self.assertFalse(any(d.startswith(PREFIX + "shared/mlx5")
                                     for d in dependencies(module)))

    def test_protocol_does_not_depend_on_models_or_sdk(self):
        deps = dependencies("shared/mlx5")
        self.assertFalse(any(d.startswith(PREFIX + "devices/") or
                             d.startswith(PREFIX + "pkg/device") for d in deps))


if __name__ == "__main__":
    unittest.main()
