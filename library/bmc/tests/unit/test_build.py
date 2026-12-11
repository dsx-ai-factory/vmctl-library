# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[2]

class BuildTests(unittest.TestCase):
    def build(self, archive, fail=False, local=False, engine="docker"):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            recipe = root / 'recipe'
            shutil.copytree(ROOT / 'bmc-mock', recipe)
            shutil.copytree(ROOT / 'adapter', root / 'adapter')
            (recipe / 'source.env').write_text('BMC_MOCK_UPSTREAM_COMMIT=test\nBMC_MOCK_UPSTREAM_ARCHIVE_URL=https://unused.invalid/source\nBMC_MOCK_UPSTREAM_ARCHIVE_SHA256=test\n')
            commands = {
                'curl': 'import sys\nfrom pathlib import Path\nPath(sys.argv[sys.argv.index("--output")+1]).touch()',
                'sha256sum': 'import sys\nsys.stdin.read()',
                'patch': 'import sys\nsys.stdin.read()',
                'tar': '\n'.join([
                    'import sys',
                    'from pathlib import Path',
                    'workspace = Path(sys.argv[sys.argv.index("-C") + 1]) / "infra-controller-test"',
                    'crate = workspace / "crates/bmc-mock"',
                    'module = crate / "src/libvirt/mod.rs"',
                    'module.parent.mkdir(parents=True)',
                    # Exercise the staging script with a stand-in for the pinned actor.
                    'module.write_text("\\n".join([',
                    '    "struct LibvirtBackend { boot_pending: Option<()> }",',
                    '    "impl LibvirtBackend {",',
                    '    "    fn fixture() -> Self { Self { boot_pending: None, } }",',
                    '    "    async fn refresh_power_state(&mut self) {",',
                    '    "        let observed = PowerState::On;",',
                    '    "        if observed == PowerState::On { self.boot_pending.take(); }",',
                    '    "    }",',
                    '    "    async fn execute_power_command(&mut self) {",',
                    '    "        let result = self.send_power_command(reset_type, boot_order).await;",',
                    '    "    }",',
                    '    "    fn dispatch(request: SessionRequest) { match request {} }",',
                    '    "}",',
                    '    "enum SessionRequest {}",',
                    ']))',
                    '(crate / "Cargo.toml").touch()',
                    '(workspace / "Cargo.lock").touch()',
                ]),
                'docker': 'import os,sys,json\nwith open(os.environ["CALL_LOG"],"a") as f: f.write(json.dumps(sys.argv[1:])+"\\n")\nif os.environ.get("FAIL_BUILD") and sys.argv[1]=="buildx": sys.exit(1)',
            }
            commands['podman'] = commands['docker'].replace('=="buildx"', 'in ("buildx", "build")')
            for name, code in commands.items():
                p=root/name;p.write_text('#!/usr/bin/env python3\n'+code+'\n');p.chmod(0o755)
            args=['sh',str(recipe/'build.sh'),'localhost/test/bmc:pin']
            if local:
                args+=['--local']
            elif archive:
                args+=['--archive',str(root/'application.tar')]
            result=subprocess.run(args,env={**os.environ,'PATH':str(root)+':'+os.environ['PATH'],
                'CALL_LOG':str(root/'calls'),'BMC_MOCK_PLATFORM':'linux/arm64', 'BMC_MOCK_CONTAINER_ENGINE':engine, 'FAIL_BUILD':'1' if fail else ''},capture_output=True,text=True)
            self.assertEqual(result.returncode,1 if fail else 0,result.stderr)
            return [json.loads(line) for line in (root/'calls').read_text().splitlines()]

    def test_archive_build_never_pushes_and_saves_loaded_image(self):
        calls=self.build(True)
        self.assertEqual(len(calls),2)
        self.assertIn('--load',calls[0])
        self.assertNotIn('--push',calls[0])
        self.assertEqual(calls[0][calls[0].index('--platform')+1],'linux/arm64')
        self.assertEqual(calls[1][:3],['image','save','--output'])
        self.assertEqual(calls[1][-1],'localhost/test/bmc:pin')

    def test_existing_registry_build_mode_remains_explicit(self):
        calls=self.build(False)
        self.assertEqual(len(calls),1)
        self.assertIn('--push',calls[0])
        self.assertNotIn('--load',calls[0])

    def test_failed_container_build_does_not_save_an_archive(self):
        calls=self.build(True, fail=True)
        self.assertEqual(len(calls),1)
        self.assertEqual(calls[0][:2],['buildx','build'])

    def test_guest_podman_build_keeps_image_local(self):
        calls = self.build(False, local=True, engine='podman')
        self.assertEqual(len(calls), 1)
        self.assertEqual(calls[0][0], 'build')
        self.assertIn('BUILDPLATFORM=linux/arm64', calls[0])
        self.assertIn('TARGETARCH=arm64', calls[0])
        self.assertNotIn('--push', calls[0])

    def test_build_uses_the_adapter_workspace_and_containerfile(self):
        calls = self.build(False, local=True, engine='podman')
        build = calls[0]
        self.assertEqual(Path(build[build.index('--file') + 1]).name, 'Containerfile')
        self.assertEqual(Path(build[-1]).name, 'infra-controller-test')
        self.assertIn('VERSION=vm-adapter-test', build)

    def test_guest_build_failure_is_terminal(self):
        calls = self.build(False, fail=True, local=True, engine='podman')
        self.assertEqual(len(calls), 1)
