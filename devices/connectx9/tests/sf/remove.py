#!/usr/bin/env python3
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
"""Wait for driver detach before deleting an SF's devlink port."""
import json
import subprocess
import sys
import time
port = sys.argv[1]
subprocess.run(['devlink', 'port', 'function', 'set', port, 'state', 'inactive'], check=True)
for _ in range(300):
    ports = json.loads(subprocess.check_output(['devlink', '-j', 'port', 'show']))['port']
    if ports[port]['function']['opstate'] == 'detached':
        break
    time.sleep(0.1)
else:
    raise RuntimeError('SF driver did not detach')
subprocess.run(['devlink', 'port', 'del', port], check=True)
