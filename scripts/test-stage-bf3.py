# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
# SPDX-License-Identifier: Apache-2.0
import importlib.util
from pathlib import Path
import tempfile
import unittest

spec = importlib.util.spec_from_file_location(
    "stage_bf3", Path(__file__).with_name("stage-bf3.py"))
stager = importlib.util.module_from_spec(spec)
spec.loader.exec_module(stager)


class StageTests(unittest.TestCase):
    def setUp(self):
        temporary = tempfile.TemporaryDirectory()
        self.addCleanup(temporary.cleanup)
        self.root = Path(temporary.name)
        self.device = self.root / "devices/bf3"
        self.shared = self.root / "shared/mlx5"
        self.device.mkdir(parents=True)
        self.shared.mkdir(parents=True)
        (self.device / "go.mod").write_text(
            f"module bf3\nreplace {stager.SHARED} => ../../shared/mlx5\n")
        (self.shared / "go.mod").write_text(f"module {stager.SHARED}\n")
        self.rom = self.device / "internal/optionrom/rom/15b3a2dc.efirom"
        self.rom.parent.mkdir(parents=True)
        self.rom.write_bytes(b"test ROM fixture")
        self.output = self.root / "build/bf3"

    def test_shared_sources_are_local_and_refresh_removes_deleted_inputs(self):
        source = self.shared / "wire.go"
        source.write_text("first")
        self.assertEqual(stager.stage(self.root, self.output),
                         self.output / "cmd/bf3")
        self.assertIn(f"replace {stager.SHARED} => ./deps/mlx5",
                      (self.output / "go.mod").read_text())
        self.assertEqual((self.output / "deps/mlx5/wire.go").read_text(), "first")
        source.write_text("second")
        stager.stage(self.root, self.output)
        self.assertEqual((self.output / "deps/mlx5/wire.go").read_text(), "second")
        source.unlink()
        stager.stage(self.root, self.output)
        self.assertFalse((self.output / "deps/mlx5/wire.go").exists())

    def test_missing_rom_is_an_error(self):
        self.rom.unlink()
        with self.assertRaisesRegex(ValueError, "option ROM is missing"):
            stager.stage(self.root, self.output)
        self.assertFalse(self.output.exists())

    def test_symlink_cannot_escape_build_inputs(self):
        (self.shared / "escape").symlink_to(self.device / "go.mod")
        with self.assertRaisesRegex(ValueError, "symlink"):
            stager.stage(self.root, self.output)

    def test_destination_cannot_recurse_into_source(self):
        with self.assertRaisesRegex(ValueError, "outside source"):
            stager.stage(self.root, self.device / "output")


if __name__ == "__main__":
    unittest.main()
