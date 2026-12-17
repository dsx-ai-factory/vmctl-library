#!/usr/bin/env python3
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
"""Qualify stock SF lifecycle and DOCA forwarding inside an isolated guest."""
import argparse
import json
from pathlib import Path
import re
import subprocess
import sys
import time

parser = argparse.ArgumentParser()
parser.add_argument('--pci', default='pci/0000:01:00.0')
parser.add_argument('--uplink', default='ens18np0')
parser.add_argument('--subnet', default='198.18.71')
parser.add_argument('--mac-prefix', default='02:00:00:09:71')
parser.add_argument('--prefix', default='sfprobe')
parser.add_argument('--output', required=True)
args = parser.parse_args()
out = Path(args.output)
out.mkdir(parents=True, exist_ok=False)
helpers = Path(__file__).resolve().parent
bridge = 'br-' + args.prefix
namespace = [args.prefix + '-a', args.prefix + '-b']
peer = args.subnet + '.2'

def run(*command, capture=False):
    result = subprocess.run(command, check=True, text=True, stdout=subprocess.PIPE if capture else None)
    return result.stdout if capture else None

def ovs(*command):
    return run('ovs-vsctl', '--timeout=60', *command)

def create(number, mac):
    return json.loads(run(sys.executable, str(helpers / 'create.py'), args.pci, str(number), mac, capture=True))

def ping(sf, ns, name, expected, size=56, count=5):
    command = ['ip', 'netns', 'exec', ns, 'ping', '-I', sf['netdev'], '-M', 'do',
               '-s', str(size), '-c', str(count), '-W', '2', peer]
    result = subprocess.run(command, text=True, stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
    (out / (name + '.log')).write_text(result.stdout)
    match = re.search(r'(\d+) packets transmitted, (\d+) received,', result.stdout)
    assert match and int(match[1]) == count and int(match[2]) == expected, (name, result.stdout)

def place(sf, ns, address):
    run('ip', 'link', 'set', sf['netdev'], 'netns', ns)
    run('ip', 'netns', 'exec', ns, 'ip', 'address', 'replace', address + '/24', 'dev', sf['netdev'])
    run('ip', 'netns', 'exec', ns, 'ip', 'link', 'set', sf['netdev'], 'up')

def attach(sf, number):
    ovs('add-port', bridge, sf['representor'], '--', 'set', 'Interface', sf['representor'],
        'type=dpdk', 'ofport_request=' + str(number))
    result = json.loads(run('ovs-vsctl', '--format=json', '--columns=ofport,error', 'list',
                            'Interface', sf['representor'], capture=True))
    assert result['data'][0] == [number, ['set', []]], result

def flows():
    for rule in ('priority=100,in_port=1,actions=output:2',
                 'priority=100,in_port=2,actions=output:1'):
        run('ovs-ofctl', 'add-flow', bridge, rule)
    run('ovs-appctl', 'revalidator/wait')

def offloaded(name):
    for _ in range(50):
        text = run('ovs-appctl', 'dpctl/dump-flows', '-m', capture=True)
        lines = [line for line in text.splitlines() if 'icmp(' in line and 'offloaded:yes' in line
                 and 'dp:doca' in line and sf[0]['representor'] in line]
        if len(lines) >= 2 and all(re.search(r'packets:[1-9]\d*', line) for line in lines):
            (out / (name + '.txt')).write_text(text)
            return
        time.sleep(0.1)
    raise AssertionError('Both ICMP directions need positive DOCA offload counters')

run('modprobe', 'mlx5_ib')
# Keep the kernel's control-plane tables in firmware mode. DOCA still programs
# its user HWS datapath; kernel HWS action-pool initialization needs extra actions.
run('devlink', 'dev', 'param', 'set', args.pci, 'name', 'flow_steering_mode',
    'value', 'dmfs', 'cmode', 'runtime')
run('devlink', 'dev', 'eswitch', 'set', args.pci, 'mode', 'switchdev')
sf = [create(101, args.mac_prefix + ':11'), create(102, args.mac_prefix + ':12')]
(out / 'created.json').write_text(json.dumps(sf, indent=2))
for i in range(2):
    run('ip', 'netns', 'add', namespace[i])
    place(sf[i], namespace[i], args.subnet + ('.1' if i == 0 else '.3'))
run('sysctl', '-w', 'vm.nr_hugepages=256')
ovs('--no-wait', 'set', 'Open_vSwitch', '.', 'other_config:doca-init=true',
    'other_config:hw-offload=true', 'other_config:hw-offload-ct-size=0',
    'other_config:flow-limit=128', 'other_config:dpdk-max-memzones=50000')
run('systemctl', 'restart', 'openvswitch-switch')
assert run('ovs-vsctl', 'get', 'Open_vSwitch', '.', 'doca_initialized', capture=True).strip() == 'true'
ovs('add-br', bridge, '--', 'set', 'Bridge', bridge, 'datapath_type=netdev')
ovs('add-port', bridge, args.uplink, '--', 'set', 'Interface', args.uplink, 'type=dpdk', 'ofport_request=1')
attach(sf[0], 2)
attach(sf[1], 3)
flows()
ping(sf[0], namespace[0], 'positive', 5)
ping(sf[0], namespace[0], 'offload-warm', 5)
offloaded('offloaded-before')
ping(sf[1], namespace[1], 'isolated', 0, count=3)
run('ovs-ofctl', 'add-flow', bridge, 'priority=200,in_port=1,actions=drop')
run('ovs-appctl', 'revalidator/wait')
ping(sf[0], namespace[0], 'withdrawn', 0, count=3)
run('ovs-ofctl', '--strict', 'del-flows', bridge, 'priority=200,in_port=1')
run('ovs-appctl', 'revalidator/wait')
ping(sf[0], namespace[0], 'restored', 5)
# Retire flow references before deleting the child function.
run('ovs-ofctl', 'del-flows', bridge)
run('ovs-appctl', 'revalidator/wait')
ovs('del-port', bridge, sf[0]['representor'])
run('ovs-appctl', 'revalidator/wait')
run(sys.executable, str(helpers / 'remove.py'), sf[0]['port'])
sf[0] = create(101, args.mac_prefix + ':11')
place(sf[0], namespace[0], args.subnet + '.1')
attach(sf[0], 2)
flows()
ping(sf[0], namespace[0], 'recreated', 5)
ping(sf[0], namespace[0], 'recreated-warm', 5)
offloaded('offloaded-after')
(out / 'recreated.json').write_text(json.dumps(sf, indent=2))
(out / 'ports.json').write_text(run('devlink', '-j', 'port', 'show', capture=True))
(out / 'interfaces.json').write_text(run('ovs-vsctl', '--format=json', '--columns=name,ofport,error', 'list', 'Interface', capture=True))
(out / 'result.json').write_text(json.dumps({'sfLifecycle': True, 'isolation': True,
    'withdrawalRecovery': True, 'recreated': True, 'docaOffloadBothDirections': True}, indent=2))
print('SF_DOCA_LIFECYCLE_ISOLATION_WITHDRAWAL_RECOVERY_PASSED')
