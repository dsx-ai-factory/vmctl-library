#!/usr/bin/env python3
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
"""Verify CI/release suite selection and failure propagation without Go builds."""
import importlib.util
from pathlib import Path
import subprocess
import unittest
from unittest.mock import patch

spec = importlib.util.spec_from_file_location("runner", Path(__file__).with_name("run-device-tests.py"))
runner = importlib.util.module_from_spec(spec)
spec.loader.exec_module(runner)


class DeviceSuiteTests(unittest.TestCase):
    @patch.object(runner.subprocess, "run")
    def test_regular_ci_keeps_race_opt_in(self, execute):
        runner.run(Path('/candidate'))
        self.assertEqual(len(execute.call_args_list), len(runner.MODULES))
        self.assertTrue(all('-race' not in call.args[0] for call in execute.call_args_list))

    @patch.object(runner.subprocess, "run")
    def test_race_uses_candidate_modules_and_shared_profile(self, execute):
        runner.run(Path('/candidate'), race=True)
        self.assertEqual(len(execute.call_args_list), len(runner.MODULES) + 1)
        for call in execute.call_args_list:
            self.assertIn('-race', call.args[0])
            self.assertIn('-count=1', call.args[0])
            self.assertTrue(call.args[0][2].startswith('/candidate/devices/'))
            self.assertTrue(call.kwargs['check'])
        self.assertEqual(execute.call_args.args[0][-4:], ['-tags', 'connectx9', './model', './functionpeer'])

    @patch.object(runner.subprocess, "run")
    def test_first_failure_stops_following_modules(self, execute):
        execute.side_effect = subprocess.CalledProcessError(23, ['go'])
        with self.assertRaises(subprocess.CalledProcessError) as raised:
            runner.run(Path('/candidate'), race=True)
        self.assertEqual(raised.exception.returncode, 23)
        self.assertEqual(execute.call_count, 1)


if __name__ == '__main__':
    unittest.main()
