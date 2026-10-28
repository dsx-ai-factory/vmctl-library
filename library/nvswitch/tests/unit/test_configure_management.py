#!/usr/bin/env python3
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0
"""The NVOS management port configuration hook."""
from pathlib import Path
import os
import subprocess
import tempfile
import unittest

SCRIPT = Path(__file__).resolve().parents[2] / 'configure-management.sh'


class ConfigureManagementTest(unittest.TestCase):
    def setUp(self):
        self.directory = tempfile.TemporaryDirectory()
        self.root = Path(self.directory.name)
        self.netplan_dir = self.root / 'netplan'
        self.netplan_dir.mkdir()
        (self.netplan_dir / '50-vm-library.yaml').write_text('parent\n')
        self.applied = self.root / 'applied'
        fake = self.root / 'netplan-command'
        fake.write_text(f'#!/bin/sh\necho "$@ umask=$(umask)" >>{self.applied}\n')
        fake.chmod(0o755)
        self.fake = fake

    def tearDown(self):
        self.directory.cleanup()

    def run_script(self, **settings):
        environment = {
            'PATH': os.environ['PATH'],
            'NVOS_NETPLAN_DIR': str(self.netplan_dir),
            'NVOS_NETPLAN_COMMAND': str(self.fake),
            **settings,
        }
        return subprocess.run(['sh', '-c', 'umask 022; exec sh "$0"', str(SCRIPT)], env=environment,
                              capture_output=True, text=True, check=False)

    def config(self):
        return (self.netplan_dir / '60-nvos-management.yaml').read_text()

    def test_without_a_management_nic_the_image_default_stays(self):
        result = self.run_script()
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertTrue((self.netplan_dir / '50-vm-library.yaml').exists())
        self.assertFalse(self.applied.exists())

    def test_static_address_replaces_the_catch_all_dhcp(self):
        result = self.run_script(NVOS_MGMT_MAC='02:71:00:00:00:10',
                                 NVOS_MGMT_ADDRESS='192.168.71.10/24',
                                 NVOS_MGMT_GATEWAY='192.168.71.1')
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(self.config(), (
            'network:\n  version: 2\n  ethernets:\n    mgmt:\n'
            '      match:\n        macaddress: "02:71:00:00:00:10"\n'
            '      dhcp4: false\n      addresses: ["192.168.71.10/24"]\n'
            '      routes:\n        - to: default\n          via: "192.168.71.1"\n'))
        self.assertFalse((self.netplan_dir / '50-vm-library.yaml').exists())
        self.assertEqual(self.applied.read_text(), 'apply umask=0022\n',
                         'networkd must be able to read what netplan generates')
        self.assertEqual((self.netplan_dir / '60-nvos-management.yaml').stat().st_mode & 0o777,
                         0o600)

    def test_management_nic_without_address_uses_dhcp(self):
        result = self.run_script(NVOS_MGMT_MAC='02:71:00:00:00:AA')
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn('macaddress: "02:71:00:00:00:aa"', self.config())
        self.assertIn('dhcp4: true', self.config())

    def test_invalid_settings_change_nothing(self):
        cases = [
            ({'NVOS_MGMT_ADDRESS': '10.0.0.1/24'},
             'NVOS_MGMT_ADDRESS and NVOS_MGMT_GATEWAY require NVOS_MGMT_MAC'),
            ({'NVOS_MGMT_MAC': '02:71:00'}, 'management mac: 02:71:00'),
            ({'NVOS_MGMT_MAC': '02:71:00:00:00:10', 'NVOS_MGMT_ADDRESS': '10.0.0.1'},
             'management address: 10.0.0.1 (expected IPv4 CIDR)'),
            ({'NVOS_MGMT_MAC': '02:71:00:00:00:10', 'NVOS_MGMT_GATEWAY': '10.0.0.1'},
             'NVOS_MGMT_GATEWAY requires NVOS_MGMT_ADDRESS'),
        ]
        for settings, detail in cases:
            with self.subTest(settings=settings):
                result = self.run_script(**settings)
                self.assertEqual(result.returncode, 1)
                self.assertEqual(result.stderr,
                                 f'nvos management configuration is invalid\n  {detail}\n')
                self.assertTrue((self.netplan_dir / '50-vm-library.yaml').exists())
                self.assertFalse(self.applied.exists())


if __name__ == '__main__':
    unittest.main()
