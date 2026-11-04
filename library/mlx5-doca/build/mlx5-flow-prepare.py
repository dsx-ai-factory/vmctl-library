#!/usr/bin/env python3
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
"""Prepare a native PF, host representor and SF1 for the direct DOCA SDK tests."""
import json
import os
from pathlib import Path
import subprocess
import sys
import time
sys.path.append('/usr/local/lib/vmctl')
from mlx5_lab import run, prepare_device

def wait_devlink(device):
    # The auxiliary sysfs directory is published before the driver registers
    # its devlink parameters. Wait for the interface we will actually use.
    deadline = time.monotonic() + 30
    while True:
        devices = json.loads(run('devlink', '-j', 'dev', 'show'))['dev']
        if device in devices:
            return
        if time.monotonic() >= deadline:
            raise ValueError(f'SF activation timed out; expected devlink device: {device}; available devices: {sorted(devices)}')
        time.sleep(.1)

def prepare():
    if os.geteuid() != 0:
        raise ValueError('run with sudo inside the DPU VM')
    run('systemctl', 'stop', 'ovs-vswitchd.service')
    pci = prepare_device()
    def sf_ports():
        ports = json.loads(run('devlink', '-j', 'port', 'show'))['port']
        return [(key, value) for key, value in ports.items()
                if key.startswith(f'pci/{pci}/') and value.get('flavour') == 'pcisf' and value.get('sfnum') == 1]
    ports = sf_ports()
    if not ports:
        run('devlink', 'port', 'add', f'pci/{pci}', 'flavour', 'pcisf', 'pfnum', '0', 'sfnum', '1')
        ports = sf_ports()
    if len(ports) != 1:
        raise ValueError(f'expected one SF1 port for {pci}; found {ports}')
    port, state = ports[0]
    if state.get('function', {}).get('state') != 'active':
        run('devlink', 'port', 'function', 'set', port, 'hw_addr', '02:dc:a0:00:00:21', 'state', 'active')
    auxiliary = Path('/sys/bus/auxiliary/devices/mlx5_core.sf.1')
    device = 'auxiliary/mlx5_core.sf.1'
    wait_devlink(device)
    run('devlink', 'dev', 'param', 'set', device, 'name', 'enable_rdma', 'value', 'false', 'cmode', 'driverinit')
    run('devlink', 'dev', 'param', 'set', device, 'name', 'enable_eth', 'value', 'true', 'cmode', 'driverinit')
    run('devlink', 'dev', 'reload', device)
    run('udevadm', 'settle', '--timeout=30')
    # The emulated single-PF fixture fixes SF1's identity. Find its netdev via
    # sysfs instead of assuming a udev interface name.
    names = [p.name for p in auxiliary.glob('**/net/*') if p.is_dir()]
    if len(names) != 1:
        raise ValueError(f'expected one SF1 Ethernet interface; found {names}')
    run('ip', 'link', 'set', names[0], 'up')
    print(json.dumps({'pci': pci, 'sf': names[0], 'representors': [f'pci/{pci},pf0vf-1', f'pci/{pci},pf0sf1']}))

if __name__ == '__main__':
    try:
        prepare()
    except subprocess.CalledProcessError as error:
        print(f'mlx5 preparation failed\n  command: {" ".join(error.cmd)}\n  system error: {error.stderr.strip()}', file=sys.stderr)
        sys.exit(1)
    except (OSError, ValueError, KeyError) as error:
        print(f'mlx5 preparation failed\n  problem: {error}', file=sys.stderr)
        sys.exit(1)
