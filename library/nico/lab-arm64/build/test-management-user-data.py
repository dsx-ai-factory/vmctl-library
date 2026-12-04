# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
# SPDX-License-Identifier: MIT
import base64
import importlib.util
import json
from pathlib import Path
import struct
import unittest

spec = importlib.util.spec_from_file_location('management', Path(__file__).with_name('management-user-data.py'))
module = importlib.util.module_from_spec(spec)
spec.loader.exec_module(module)


class UserDataTests(unittest.TestCase):
    def setUp(self):
        blob = struct.pack('>I', 11) + b'ssh-ed25519' + struct.pack('>I', 32) + bytes(range(32))
        self.key = 'ssh-ed25519 ' + base64.b64encode(blob).decode()

    def test_management_and_default_user_receive_only_public_key(self):
        data = json.loads(module.user_data(self.key + ' comment\n').split('\n', 1)[1])
        self.assertEqual(data['users'][0], 'default')
        self.assertEqual(data['users'][1]['name'], 'vm')
        self.assertEqual(data['users'][1]['ssh_authorized_keys'], [self.key])
        self.assertEqual(data['ssh_authorized_keys'], [self.key])
        self.assertIn(self.key, data['write_files'][0]['content'])
        self.assertTrue(data['write_files'][0]['append'])

    def test_rejects_private_multiple_malformed_and_wrong_algorithm(self):
        for key in ['-----BEGIN OPENSSH PRIVATE KEY-----', self.key + '\n' + self.key,
                    'ssh-ed25519 !!!!', 'ssh-ed25519 YWJj', self.key.replace('ssh-ed25519', 'ssh-rsa', 1)]:
            with self.subTest(key=key), self.assertRaises(ValueError):
                module.user_data(key)


if __name__ == '__main__':
    unittest.main()
