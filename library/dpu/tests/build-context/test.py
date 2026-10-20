#!/usr/bin/env python3
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0
"""Exercise the source-input hook with an isolated source-staging provider."""
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import tempfile
import unittest

DPU = Path(__file__).resolve().parents[2]
PACKAGES = ['library/dpu/build/cmd/hardware-init', 'library/dpu/build/cmd/firmware-media',
            'library/dpu/build/cmd/firmware-installer']


class BuildContext(unittest.TestCase):
    def test_hook_stages_only_native_sources_and_removes_retired_inputs(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            image = root / 'library/dpu'
            shutil.copytree(DPU / 'build', image / 'build',
                            ignore=shutil.ignore_patterns('inputs', 'output', '__pycache__'))
            shutil.copy2(DPU / 'build-inputs.sh', image)
            nico = root / 'library/nico'
            nico.mkdir()
            shutil.copy2(DPU.parent / 'nico/resolve-revision.sh', nico)
            revision = 'a' * 40
            (nico / 'source.env').write_text(f'NICO_UPSTREAM_COMMIT={revision}\n')
            scripts = root / 'scripts'
            scripts.mkdir()
            (scripts / 'stage-go-source.py').write_text('''import json, pathlib, sys
output = pathlib.Path(sys.argv[1])
output.mkdir(parents=True, exist_ok=True)
(output / 'packages.json').write_text(json.dumps(sys.argv[2:]))
''')
            binary = root / 'bin'
            binary.mkdir()
            for name in ('go', 'aarch64-linux-gnu-gcc', 'curl'):
                command = binary / name
                command.write_text('#!/bin/sh\necho "unexpected compiler/network invocation" >&2\nexit 89\n')
                command.chmod(0o755)
            env = dict(os.environ, PATH=str(binary) + os.pathsep + os.environ['PATH'], NICO_VERSION=revision)
            context = image / 'build'
            inputs = context / 'inputs'
            inputs.mkdir()
            obsolete = ('nico_scout_binary', 'nico-hardware-shim', 'nico-flint', 'mlx5-backend',
                        'nico_local_hardware_init_binary', 'nico_local_firmware_media_binary',
                        'nico_local_firmware_installer_binary')
            for name in obsolete:
                (inputs / name).write_text('old binary')
            (inputs / 'dma-driver').mkdir()
            (inputs / 'dma-driver/old.c').write_text('old source')
            for _ in range(2):
                subprocess.run(['bash', str(image / 'build-inputs.sh')], env=env, check=True, capture_output=True)
                self.assertEqual(json.loads((inputs / 'go-source/packages.json').read_text()), PACKAGES)
                self.assertEqual((inputs / 'nico-revision').read_text().strip(), revision)
                for name in (*obsolete, 'dma-driver'):
                    self.assertFalse((inputs / name).exists(), name)
            isolated = root / 'isolated'
            shutil.copytree(context, isolated)
            for value in re.findall(r'^\s*(?:source|script)\s*=\s*"([^"]+)"',
                                    (isolated / 'Image.pkr.hcl').read_text(), re.M):
                if value.startswith('github.com/'):
                    continue
                path = (isolated / value).resolve()
                self.assertTrue(path.is_relative_to(isolated), value)
                self.assertTrue(path.exists(), value)


if __name__ == '__main__':
    unittest.main()
