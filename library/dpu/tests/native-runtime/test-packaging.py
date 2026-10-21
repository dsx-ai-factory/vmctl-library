#!/usr/bin/env python3
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0
"""Exercise native runtime packaging in a private filesystem with stub installers."""
import json
import os
from pathlib import Path
import re
import subprocess
import tempfile
import unittest

DPU = Path(os.environ.get('DPU_TEST_SOURCE', Path(__file__).resolve().parents[2]))
BUILD = DPU / 'build'


class NativePackaging(unittest.TestCase):
    def test_guest_build_only_emits_native_helpers(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            source = root / 'source'
            source.mkdir()
            (source / 'image-build-go.sh').write_text('''#!/usr/bin/env bash
set -euo pipefail
python3 - "$3" "$4" <<'END'
import json, os, pathlib, sys
pathlib.Path(sys.argv[1]).write_text('fixture binary')
with open(os.environ['BUILD_LOG'], 'a') as log:
    log.write(json.dumps([sys.argv[2], os.environ['CGO_ENABLED']]) + '\\n')
END
''')
            output = root / 'output'
            log = root / 'log'
            subprocess.run(['bash', str(BUILD / 'build-go-tools.sh'), str(source), str(output)],
                           env=dict(os.environ, BUILD_LOG=str(log)), check=True)
            self.assertEqual({p.name for p in output.iterdir()}, {
                'nico-local-hardware-init', 'nico-local-dpf-media-seed', 'nico-local-firmware-installer'})
            calls = [json.loads(line) for line in log.read_text().splitlines()]
            self.assertEqual(len(calls), 3)
            self.assertTrue(all(cgo == '0' for _, cgo in calls))

    def install_runtime(self, root, fail=''):
        for path in ('tmp', 'usr/bin', 'opt/cni/bin', 'etc', 'bin'):
            (root / path).mkdir(parents=True, exist_ok=True)
        for path in ('usr/bin/flint', 'opt/cni/bin/loopback'):
            p = root / path
            p.write_text('#!/bin/sh\nexit 0\n')
            p.chmod(0o755)
        recipe = (BUILD / 'Image.pkr.hcl').read_text()
        for source, destination in re.findall(
                r'provisioner "file" \{\s*source\s*= "([^"]+)"\s*destination\s*= "([^"]+)"\s*\}', recipe):
            src = BUILD / source
            if src.is_file():
                (root / destination.lstrip('/')).write_bytes(src.read_bytes())
        for name in ('install-nico-local-kubernetes', 'install-nico-local-doca-openvswitch', 'configure-hbn-apparmor'):
            p = root / 'tmp' / name
            p.write_text('#!/bin/sh\nprintf "%s\\n" "' + name + '" >>"$INSTALL_LOG"\n' +
                         ('exit 17\n' if fail == name else 'exit 0\n'))
            p.chmod(0o755)
        systemctl = root / 'bin/systemctl'
        systemctl.write_text('#!/bin/sh\nprintf "%s\\n" "$*" >>"$INSTALL_LOG"\n')
        systemctl.chmod(0o755)
        script = (BUILD / 'install-native-runtime.sh').read_text()
        # Rewrite only the test copy; no installation command targets host paths.
        script = re.sub(r'(?<![\w/])/(tmp|etc|usr|opt|var|run|data)(?=/|\s|$)',
                        lambda match: str(root / match.group(1)), script)
        result = subprocess.run(['bash', '-c', script], capture_output=True, text=True,
                                env=dict(os.environ, PATH=str(root / 'bin') + os.pathsep + os.environ['PATH'],
                                         INSTALL_LOG=str(root / 'install.log')))
        return result

    def test_install_runtime_packages_native_payload_without_site_configuration(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            result = self.install_runtime(root)
            self.assertEqual(result.returncode, 0, result.stderr)
            self.assertEqual((root / 'usr/share/vm/dpu-runtime').read_text(), 'native-v1\n')
            for name in ('nico-local-native-network', 'nico-local-native-ovs', 'run-nico-dpu-scout',
                         'nico-local-disable-gro', 'nico-local-configure-kubelet-node-ip'):
                self.assertTrue(os.access(root / 'usr/local/libexec' / name, os.X_OK), name)
            for name in ('nico-local-native-network', 'nico-local-hardware-init',
                         'nico-local-firmware-status', 'nico-local-dpf-media-seed', 'nico-local-ovs-sockets'):
                self.assertTrue((root / 'etc/systemd/system' / (name + '.service')).is_file(), name)
            self.assertEqual(json.loads((root / 'etc/cni/net.d/99-loopback.conf').read_text())['type'], 'loopback')
            for path in ('etc/vm/nico-local-defaults', 'usr/local/libexec/vm-first-boot',
                         'etc/ssh/sshd_config.d/01-nico-local-debug.conf', 'usr/local/bin/flint',
                         'usr/local/bin/nico-hardware-shim', 'usr/local/bin/mlx5-backend'):
                self.assertFalse((root / path).exists(), path)
            log = (root / 'install.log').read_text()
            self.assertIn('install-nico-local-kubernetes', log)
            self.assertIn('install-nico-local-doca-openvswitch', log)
            self.assertIn('enable nico-local-native-network.service', log)

    def test_failed_package_install_does_not_publish_contract(self):
        for installer in ('install-nico-local-kubernetes', 'install-nico-local-doca-openvswitch'):
            with self.subTest(installer=installer), tempfile.TemporaryDirectory() as directory:
                root = Path(directory)
                result = self.install_runtime(root, fail=installer)
                self.assertEqual(result.returncode, 17, result.stderr)
                self.assertFalse((root / 'usr/share/vm/dpu-runtime').exists())

    def test_context_is_self_contained_and_hardware_init_is_gated(self):
        recipe = (BUILD / 'Image.pkr.hcl').read_text()
        sources = re.findall(r'^\s*(?:source|script)\s*= "([^"]+)"', recipe, re.M)
        for source in sources:
            if source.startswith('github.com/'):
                continue
            path = BUILD / source
            self.assertTrue(path.resolve().is_relative_to(BUILD.resolve()), source)
            if not source.startswith('inputs/'):
                self.assertTrue(path.is_file(), source)
        self.assertIn('ConditionPathExists=/sys/bus/pci/devices/0000:03:00.0/net',
                      (BUILD / 'nico-local-hardware-init.service').read_text())
        self.assertIn('ConditionPathExists=/run/nico-native-ovs-configured',
                      (BUILD / '30-initial-config.conf').read_text())
        provisions = (BUILD / 'provision.sh').read_text()
        for retired in ('podman', 'mlx5-packet-dma', '/opt/mlx5-ovs', 'nico-flint', 'nico-hardware-shim', 'mlx5-backend'):
            self.assertNotIn(retired, provisions)
        for retired in ('nico-hardware-shim', 'vm-nico-dpu-agent', 'vm-nico-dhcp-server', 'mlx5-backend', 'mlx5-ovs', 'mlx5-ovsdb'):
            self.assertFalse((BUILD / (retired + '.service')).exists())


if __name__ == '__main__':
    unittest.main()
