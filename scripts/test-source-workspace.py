#!/usr/bin/env python3
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
import importlib.util
from pathlib import Path
import tempfile
import unittest

spec = importlib.util.spec_from_file_location(
    "workspace", Path(__file__).with_name("source-workspace.py"))
workspace = importlib.util.module_from_spec(spec)
spec.loader.exec_module(workspace)


class WorkspaceTests(unittest.TestCase):
    def setUp(self):
        self.temporary = tempfile.TemporaryDirectory()
        self.addCleanup(self.temporary.cleanup)
        self.root = Path(self.temporary.name)
        self.core, self.library, self.example = [
            self.root / name for name in ("core", "library", "example")]
        self.layers = {self.core: {}, self.library: {}, self.example: {}}

    def add(self, root, name, text):
        path = root / name
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(text)
        self.layers[root][name] = path
        return path

    def plan(self, kind):
        return workspace.plan(self.core, self.library, self.example, kind,
                              scan=self.layers.__getitem__)

    def test_owned_tree_replacement_does_not_resurrect_removed_files(self):
        self.add(self.core, "library/dpu/shims/legacy.go", "old")
        self.add(self.core, "library/dpu/build/runtime", "old runtime")
        self.add(self.core, "library/roots/base/build/recipe", "core parent")
        self.add(self.library, "library/dpu/build/runtime", "native")
        files = self.plan("library")
        self.assertNotIn("library/dpu/shims/legacy.go", files)
        self.assertEqual(files["library/dpu/build/runtime"].read_text(), "native")
        self.assertIn("library/roots/base/build/recipe", files)

    def test_shared_device_code_replaces_old_root_locations(self):
        self.add(self.core, "shared/mlx5/model/old.go", "old")
        self.add(self.core, "shared/firmware/worker.go", "old")
        self.add(self.library, "devices/mlx5/shared/model/model.go", "current")
        files = self.plan("library")
        self.assertNotIn("shared/mlx5/model/old.go", files)
        self.assertNotIn("shared/firmware/worker.go", files)
        self.assertIn("devices/mlx5/shared/model/model.go", files)

    def test_examples_override_core_but_keep_core_source_support(self):
        self.add(self.core, "examples/nico-local/removed", "old")
        self.add(self.core, "scripts/stage-go-source.py", "stager")
        self.add(self.example, "examples/nico-local/prepare.sh", "new")
        files = self.plan("examples")
        self.assertNotIn("examples/nico-local/removed", files)
        self.assertIn("scripts/stage-go-source.py", files)
        self.assertEqual(files["examples/nico-local/prepare.sh"].read_text(), "new")

    def test_examples_build_the_library_nvlink_switch(self):
        # nico-local's NVLink rack builds library/nvswitch from the workspace.
        self.add(self.library, "library/nvswitch/arm64/build-inputs.sh", "stage")
        files = self.plan("examples")
        self.assertEqual(files["library/nvswitch/arm64/build-inputs.sh"].read_text(), "stage")

    def test_examples_include_bluefield_fru_device(self):
        self.add(self.library, "devices/bluefield-fru/main.go", "fru")
        files = self.plan("examples")
        self.assertEqual(files["devices/bluefield-fru/main.go"].read_text(), "fru")

    def test_examples_include_bluefield_mctp_device(self):
        self.add(self.library, "devices/bluefield-mctp/main.go", "mctp")
        files = self.plan("examples")
        self.assertEqual(files["devices/bluefield-mctp/main.go"].read_text(), "mctp")

    def test_standalone_example_replaces_its_entire_core_tree(self):
        self.add(self.core, "examples/nico-netris/retired/recipe", "old")
        self.add(self.example, "run-demo.py", "current")
        files = self.plan("nico-netris")
        self.assertEqual(list(files), ["examples/nico-netris/run-demo.py"])

    def test_refresh_updates_sources_removes_deleted_files_keeps_outputs(self):
        source = self.add(self.core, "build/run.sh", "first")
        source.chmod(0o755)
        destination = self.root / "workspace"
        workspace.materialize(destination, {"build/run.sh": source})
        generated = destination / "build/output"
        generated.write_text("preserved")
        source.write_text("second")
        workspace.materialize(destination, {"build/run.sh": source})
        self.assertEqual((destination / "build/run.sh").read_text(), "second")
        self.assertEqual((destination / "build/run.sh").stat().st_mode & 0o777, 0o755)
        workspace.materialize(destination, {})
        self.assertFalse((destination / "build/run.sh").exists())
        self.assertEqual(generated.read_text(), "preserved")

    def test_unowned_destination_is_not_overwritten(self):
        destination = self.root / "existing"
        destination.mkdir()
        with self.assertRaisesRegex(ValueError, "unowned directory"):
            workspace.materialize(destination, {})

    def test_output_cannot_escape_through_path_or_symlink(self):
        destination = self.root / "workspace"
        workspace.materialize(destination, {})
        (destination / "outside").symlink_to(self.root, target_is_directory=True)
        for name in ("../escape", "/absolute", "outside/escape"):
            with self.subTest(name=name), self.assertRaises(ValueError):
                workspace.safe_target(destination, name)


if __name__ == "__main__":
    unittest.main()
