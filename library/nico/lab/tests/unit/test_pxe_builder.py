# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT

import subprocess
import tempfile
import unittest
from pathlib import Path


NICO = Path(__file__).resolve().parents[3]


class BuilderTest(unittest.TestCase):
    def run_builder(self, root, image="", missing=False, cached=False):
        ipxe = root / "pxe/ipxe"
        for name in ("upstream/src/Makefile", "local/embed.ipxe", "local/general.h",
                     "local/branding.h", "local/settings.h",
                     "local/0001-fix-update-to-allow-iPXE-to-boot-on-BlueField-NICs.patch"):
            if missing and name.endswith("Makefile"):
                continue
            path = ipxe / name
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_text("source")
        (root / "work").mkdir()
        script = (NICO / "lab/build/build-pxe-artifacts.sh").read_text()
        self.assertEqual(script, (NICO / "lab-arm64/build/build-pxe-artifacts.sh").read_text())
        start = script.index('if [[ ! -d "$work_dir/ipxe"')
        end = script.index("docker run --rm", start)
        return subprocess.run(["bash", "-euc", """
cached=$2
vendor_source=$PWD
work_dir=$PWD/work
builder_base_image=base
NICO_LOCAL_PXE_BUILDER_IMAGE=$1
builder_image=${1:-local}
docker() {
  echo "$1 $2" >>calls
  [[ $1 != image || $2 != inspect || $cached == true ]]
}
""" + script[start:end], "test", image, str(cached).lower()],
                              cwd=root, capture_output=True, text=True)

    def test_builder_sources(self):
        for image in ("", "prebuilt"):
            with self.subTest(image=image), tempfile.TemporaryDirectory() as directory:
                root = Path(directory)
                result = self.run_builder(root, image)
                self.assertEqual(result.returncode, 0, result.stderr)
                calls = (root / "calls").read_text().splitlines()
                self.assertEqual(calls.pop(0), "image inspect")
                if image:
                    self.assertEqual(calls, ["pull prebuilt"])
                else:
                    self.assertEqual(calls[0], "pull base")
                    self.assertEqual([c.split()[0] for c in calls[1:]],
                                     ["create", "start", "commit", "rm"])
                staged = root / "work/ipxe/upstream/src/Makefile"
                self.assertEqual(staged.read_text(), "source")
                staged.write_text("patched")
                self.assertEqual((root / "pxe/ipxe/upstream/src/Makefile").read_text(), "source")

    def test_cached_builder_still_stages_ipxe(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            result = self.run_builder(root, cached=True)
            self.assertEqual(result.returncode, 0, result.stderr)
            self.assertEqual((root / "calls").read_text().splitlines(), ["image inspect"])
            self.assertTrue((root / "work/ipxe/local/embed.ipxe").is_file())

    def test_missing_upstream_fails_before_docker(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            result = self.run_builder(root, missing=True)
            self.assertNotEqual(result.returncode, 0)
            self.assertIn("upstream/src/Makefile", result.stderr)
            self.assertFalse((root / "calls").exists())
