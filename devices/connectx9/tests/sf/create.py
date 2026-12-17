#!/usr/bin/env python3
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
"""Create and fully probe one SF using stock devlink; emit discovered identities."""
import json
from pathlib import Path
import subprocess
import sys
import time

pci, number, mac = sys.argv[1:]

def call(*args):
    subprocess.run(args, check=True, stdout=subprocess.DEVNULL)

def data(*args):
    return json.loads(subprocess.check_output(args))

before = set(data('devlink', '-j', 'dev', 'show')['dev'])
# `port add` emits incomplete JSON on some iproute2 builds; use `port show`.
call('devlink', 'port', 'add', pci, 'flavour', 'pcisf', 'pfnum', str(int(pci.rsplit('.', 1)[1], 16)), 'sfnum', number)
port, info = next((k, v) for k, v in data('devlink', '-j', 'port', 'show')['port'].items()
                  if k.startswith(pci + '/') and v.get('sfnum') == int(number))
call('devlink', 'port', 'function', 'set', port, 'hw_addr', mac)
call('devlink', 'port', 'function', 'set', port, 'state', 'active')
for _ in range(100):
    added = set(data('devlink', '-j', 'dev', 'show')['dev']) - before
    auxiliary = [name for name in added if name.startswith('auxiliary/mlx5_core.sf.')]
    if len(auxiliary) == 1:
        break
    time.sleep(0.1)
else:
    raise RuntimeError('SF auxiliary device did not appear')
auxiliary = auxiliary[0]
call('devlink', 'dev', 'param', 'set', auxiliary, 'name', 'enable_eth', 'value', 'true', 'cmode', 'driverinit')
call('devlink', 'dev', 'reload', auxiliary)
for _ in range(100):
    matches = [p.name for p in Path('/sys/class/net').iterdir()
               if (p / 'address').read_text().strip() == mac.lower()]
    if len(matches) == 1:
        break
    time.sleep(0.1)
else:
    raise RuntimeError('SF Ethernet interface did not appear')
# udev can rename the representor after `port add` returns.
info = data('devlink', '-j', 'port', 'show')['port'][port]
if info['netdev'] == matches[0]:
    raise RuntimeError('SF endpoint and representor unexpectedly share a netdev')
print(json.dumps(dict(port=port, auxiliary=auxiliary, netdev=matches[0],
                      representor=info['netdev'], number=int(number))))
