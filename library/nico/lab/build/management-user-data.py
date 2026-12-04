#!/usr/bin/env python3
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
# SPDX-License-Identifier: MIT
"""Produce cloud-init data from one explicitly supplied Ed25519 public key."""
import base64
import binascii
import json
from pathlib import Path
import shlex
import struct
import sys


def user_data(value):
    parts = value.strip().split()
    if len(value.strip().splitlines()) != 1 or len(parts) < 2 or parts[0] != 'ssh-ed25519':
        raise ValueError('expected one ssh-ed25519 public key')
    try:
        blob = base64.b64decode(parts[1], validate=True)
    except (ValueError, binascii.Error) as error:
        raise ValueError('invalid public-key encoding') from error
    expected = struct.pack('>I', 11) + b'ssh-ed25519' + struct.pack('>I', 32)
    if not blob.startswith(expected) or len(blob) != len(expected) + 32:
        raise ValueError('invalid Ed25519 public-key structure')
    key = ' '.join(parts[:2])
    data = {'users': ['default', {'name': 'vm', 'lock_passwd': True,
            'shell': '/bin/bash', 'sudo': ['ALL=(ALL) NOPASSWD:ALL'],
            'ssh_authorized_keys': [key]}], 'ssh_authorized_keys': [key],
            'write_files': [{'path': '/etc/vm/environment', 'owner': 'root:root',
                'permissions': '0644', 'append': True,
                'content': '\nVM_SSH_AUTHORIZED_KEY=' + shlex.quote(key) + '\n'}]}
    return '#cloud-config\n' + json.dumps(data, indent=2) + '\n'


if __name__ == '__main__':
    try:
        if len(sys.argv) != 2:
            raise ValueError('usage: management-user-data.py PUBLIC_KEY_FILE')
        print(user_data(Path(sys.argv[1]).read_text()), end='')
    except (OSError, ValueError) as error:
        sys.exit(str(error))
