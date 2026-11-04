#!/usr/bin/env python3
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
import json
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import patch
sys.dont_write_bytecode = True
sys.path.insert(0, str(Path(__file__).parents[1] / 'build'))
import mlx5_software as software

class SoftwareOwnership(unittest.TestCase):
    def test_foreign_filters_are_rejected_without_mutation(self):
        with tempfile.TemporaryDirectory() as directory, patch.object(software, 'STATE', Path(directory) / 'state'), \
             patch.object(software, 'interfaces', return_value=['uplink', 'host']), \
             patch.object(software, 'run', side_effect=[json.dumps([{'kind': 'clsact'}]), json.dumps([{'pref': 123}]), '', '']) as run:
            with self.assertRaisesRegex(ValueError, 'conflicting TC ingress filters on uplink'):
                software.set_software('0000:01:00.0')
            self.assertTrue(all('add' not in call.args and 'del' not in call.args for call in run.call_args_list))

    def test_cleanup_preserves_unrelated_filters(self):
        with tempfile.TemporaryDirectory() as directory:
            state = Path(directory) / 'state'
            state.write_text(json.dumps({'pci': 'pci', 'interfaces': ['uplink', 'host'], 'promiscuous': {'uplink': False, 'host': True}}))
            with patch.object(software, 'STATE', state), patch.object(software, 'interfaces', return_value=['uplink', 'host']), \
                 patch.object(software, 'run', side_effect=[json.dumps([{'pref': 123}, {'pref': 49152}]), '', json.dumps([{'pref': 123}]), '', '']) as run:
                software.clear_software('pci')
                self.assertEqual([c.args for c in run.call_args_list if 'del' in c.args],
                                 [('tc', 'filter', 'del', 'dev', 'uplink', 'ingress', 'pref', '49152')])
                self.assertIn(unittest.mock.call('ip', 'link', 'set', 'dev', 'uplink', 'promisc', 'off'), run.call_args_list)
                self.assertIn(unittest.mock.call('ip', 'link', 'set', 'dev', 'host', 'promisc', 'on'), run.call_args_list)
                self.assertFalse(state.exists())

    def test_changed_device_owner_is_not_cleaned_up(self):
        with tempfile.TemporaryDirectory() as directory:
            state = Path(directory) / 'state'; state.write_text(json.dumps({'pci': 'old', 'interfaces': ['uplink', 'host']}))
            with patch.object(software, 'STATE', state), patch.object(software, 'run') as run:
                with self.assertRaisesRegex(ValueError, 'software-forwarding owner changed'):
                    software.clear_software('new')
                run.assert_not_called()
                self.assertTrue(state.exists())

if __name__ == '__main__':
    unittest.main()
