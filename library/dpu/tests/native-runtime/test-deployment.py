#!/usr/bin/env python3
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0
"""Exercise the shared guest bootstrap against a private, mocked guest filesystem."""
import os
from pathlib import Path
import re
import subprocess
import tempfile
import unittest

BUILD = Path(__file__).resolve().parents[2] / 'build'


class Deployment(unittest.TestCase):
    def run_guest(self, root, mode='dpf', gateway='192.0.2.1', scout_failure=False):
        for path in ('etc/vm', 'usr/local/libexec', 'sys/class/net/admin0', 'sys/class/net/fabric0',
                     'sys/class/dmi/id', 'etc/systemd/network', 'run', 'dev', 'bin'):
            (root / path).mkdir(parents=True, exist_ok=True)
        (root / 'etc/vm/nico-local-defaults').write_text(
            "DPU_CONTROL_MODE=dpf\nNICO_CORE_API=https://controller.test:1079\n"
            "NICO_KUBERNETES_SERVICE_CIDR=10.96.0.0/12\n"
            "NICO_BOOTSTRAP_SERVICE_CIDR=198.51.100.0/24\nNICO_BOOTSTRAP_SERVICE_GATEWAY=192.0.2.254\n")
        (root / 'etc/vm/environment').write_text(
            f'DPU_CONTROL_MODE={mode}\nNICO_BOOTSTRAP_SERVICE_GATEWAY={gateway}\n'
            'DPU_FACTORY_MAC=02:00:00:01:00:02\nDPU_MACHINE_INTERFACE_ID=fixture-id\n'
            'NICO_DPF_REGISTRY=registry.test:5000\nNICO_SITE_ADMIN_PREFIX=192.0.2.0/24\n'
            'NICO_SITE_BMC_GATEWAY=192.0.2.2\nNICO_PXE_URL=http://pxe.test:8080\n')
        for name, mac in (('admin0', '02:00:00:01:00:03'), ('fabric0', '02:00:00:01:00:04')):
            (root / f'sys/class/net/{name}/address').write_text(mac + '\n')
        (root / 'sys/class/dmi/id/product_serial').write_text('serial-fixture\n')
        (root / 'usr/local/libexec/vm-interface-discovery').write_text('''interface_for_pci_slot() {
  case "$1" in 00:03.0) echo admin0;; 00:04.0) echo fabric0;; *) return 1;; esac
}
host_link_mac() { echo 02:00:00:01:00:05; }
secondary_fabric_mac() { echo 02:00:00:01:00:06; }
interface_for_mac() {
  case "$1" in 02:00:00:01:00:05) echo host0;; 02:00:00:01:00:06) echo fabric1;; *) return 1;; esac
}
''')
        (root / 'usr/local/libexec/vm-machine-interface-id').touch()
        for name in ('ip', 'systemctl'):
            p = root / 'bin' / name
            p.write_text('#!/bin/sh\nprintf "%s\\n" "' + name + ' $*" >>"$CALL_LOG"\n')
            p.chmod(0o755)
        for name in ('nico-local-configure-kubelet-node-ip', 'run-nico-dpu-scout'):
            p = root / 'usr/local/libexec' / name
            p.write_text('#!/bin/sh\nprintf "%s\\n" "' + name + '" >>"$CALL_LOG"\n' +
                         ('exit 17\n' if scout_failure and name == 'run-nico-dpu-scout' else ''))
            p.chmod(0o755)
        script = (BUILD / 'configure-deployment.sh').read_text()
        script = re.sub(r'(?<![\w/])/(etc|usr|sys|run|dev)(?=/|\s|$)',
                        lambda match: str(root / match.group(1)), script)
        return subprocess.run(['sh', '-c', script], capture_output=True, text=True,
                              env=dict(os.environ, PATH=str(root / 'bin') + os.pathsep + os.environ['PATH'],
                                       CALL_LOG=str(root / 'calls')))

    def test_deployment_uses_runtime_routes_and_orders_hardware_restart(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            result = self.run_guest(root)
            self.assertEqual(result.returncode, 0, result.stderr)
            network = (root / 'etc/systemd/network/01-vm-nico-admin.network').read_text()
            self.assertIn('Destination=198.51.100.0/24\nGateway=192.0.2.1', network)
            self.assertNotIn('192.168.50.250', network)
            self.assertIn('IPv6LinkLocalAddressGenerationMode=eui64', network)
            self.assertIn('LinkLocalAddressing=ipv6', network)
            calls = (root / 'calls').read_text()
            self.assertLess(calls.index('systemctl daemon-reload'), calls.index('systemctl restart nico-local-hardware-init.service'))
            self.assertTrue((root / 'run/vm-behavioral-dpu-ready').exists())
            self.assertEqual((root / 'etc/vm/environment').stat().st_mode & 0o777, 0o600)
            self.assertIn('DPU_SERIAL=serial-fixture', (root / 'etc/vm/environment').read_text())
            self.assertIn('interface-id = "fixture-id"', (root / 'etc/forge/config.toml').read_text())

    def test_invalid_mode_fails_before_network_changes(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            result = self.run_guest(root, mode='legacy')
            self.assertNotEqual(result.returncode, 0)
            self.assertIn('unsupported DPU_CONTROL_MODE', result.stderr)
            self.assertFalse((root / 'calls').exists())
            self.assertFalse((root / 'run/vm-behavioral-dpu-ready').exists())

    def test_failed_scout_does_not_report_ready(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            result = self.run_guest(root, scout_failure=True)
            self.assertEqual(result.returncode, 17, result.stderr)
            self.assertFalse((root / 'run/vm-behavioral-dpu-ready').exists())
            self.assertIn('ERROR', (root / 'dev/console').read_text())


if __name__ == '__main__':
    unittest.main()
