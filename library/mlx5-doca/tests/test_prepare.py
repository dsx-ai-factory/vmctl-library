#!/usr/bin/env python3
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
import importlib.util
import json
from pathlib import Path
import sys
import unittest
from unittest.mock import patch
sys.dont_write_bytecode = True
sys.path.insert(0, str(Path(__file__).parents[1] / 'build'))
spec = importlib.util.spec_from_file_location('prepare', Path(__file__).parents[1] / 'build/mlx5-flow-prepare.py')
prepare = importlib.util.module_from_spec(spec)
spec.loader.exec_module(prepare)

class AuxiliaryReadiness(unittest.TestCase):
    def test_sysfs_presence_does_not_imply_devlink_registration(self):
        device = 'auxiliary/mlx5_core.sf.1'
        with patch.object(prepare, 'run', side_effect=[json.dumps({'dev': {}}), json.dumps({'dev': {device: {}}})]) as run, patch.object(prepare.time, 'sleep') as sleep:
            prepare.wait_devlink(device)
        self.assertEqual(run.call_count, 2)
        sleep.assert_called_once_with(.1)

    def test_timeout_names_missing_device(self):
        with patch.object(prepare, 'run', return_value=json.dumps({'dev': {'pci/0000:01:00.0': {}}})), patch.object(prepare.time, 'monotonic', side_effect=[0, 31]):
            with self.assertRaisesRegex(ValueError, 'expected devlink device: auxiliary/mlx5_core.sf.1'):
                prepare.wait_devlink('auxiliary/mlx5_core.sf.1')

if __name__ == '__main__':
    unittest.main()
