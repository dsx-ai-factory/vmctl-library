# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
"""Explicit Linux TC forwarding for the same-device software baseline."""
import json
from pathlib import Path
from mlx5_lab import run

STATE = Path('/run/vmctl-mlx5-software.json')
PREFERENCE = '49152'

def interfaces(pci):
    native = {p.name for p in (Path('/sys/bus/pci/devices') / pci / 'net').iterdir()}
    ports = json.loads(run('devlink', '-j', 'port', 'show'))['port']
    uplinks = [v['netdev'] for v in ports.values() if v.get('netdev') in native and v.get('flavour') == 'physical']
    hosts = [v['netdev'] for v in ports.values() if v.get('netdev') in native and v.get('flavour') == 'pcipf' and v.get('external')]
    if len(uplinks) != 1 or len(hosts) != 1:
        raise ValueError(f'expected one uplink and host representor for {pci}; uplinks={uplinks}, hosts={hosts}')
    return [uplinks[0], hosts[0]]

def filters(interface):
    return json.loads(run('tc', '-j', 'filter', 'show', 'dev', interface, 'ingress'))

def clear_software(pci):
    if not STATE.exists():
        return
    state = json.loads(STATE.read_text())
    if state['pci'] != pci or state['interfaces'] != interfaces(pci):
        raise ValueError(f'software-forwarding owner changed; expected PCI {state["pci"]} with interfaces {state["interfaces"]}; actual PCI {pci}')
    for interface in state['interfaces']:
        owned = [f for f in filters(interface) if f.get('pref') == int(PREFERENCE)]
        if owned:
            run('tc', 'filter', 'del', 'dev', interface, 'ingress', 'pref', PREFERENCE)
    for interface in state['interfaces']:
        run('ip', 'link', 'set', 'dev', interface, 'promisc', 'on' if state['promiscuous'][interface] else 'off')
    STATE.unlink()

def set_software(pci):
    clear_software(pci)
    links = interfaces(pci)
    for interface in links:
        qdiscs = json.loads(run('tc', '-j', 'qdisc', 'show', 'dev', interface))
        if any(q['kind'] == 'ingress' for q in qdiscs):
            raise ValueError(f'conflicting ingress qdisc on {interface}; remove it before benchmarking')
        if any(q['kind'] == 'clsact' for q in qdiscs):
            existing = filters(interface)
            if existing:
                raise ValueError(f'conflicting TC ingress filters on {interface}; expected none; actual {existing}')
        else:
            run('tc', 'qdisc', 'add', 'dev', interface, 'clsact')
    promiscuous = {interface: 'PROMISC' in json.loads(run('ip', '-j', 'link', 'show', 'dev', interface))[0]['flags'] for interface in links}
    STATE.write_text(json.dumps({'pci': pci, 'interfaces': links, 'promiscuous': promiscuous}) + '\n')
    try:
        for interface in links:
            run('ip', 'link', 'set', 'dev', interface, 'promisc', 'on')
        for source, target in (links, links[::-1]):
            run('tc', 'filter', 'add', 'dev', source, 'ingress', 'pref', PREFERENCE,
                'protocol', 'all', 'matchall', 'skip_hw', 'action', 'mirred', 'egress', 'redirect', 'dev', target)
    except Exception as primary:
        # The caller renders the primary error; preserve any rollback failure too.
        try:
            clear_software(pci)
        except Exception as cleanup:
            raise RuntimeError(f'software forwarding setup failed: {primary}; rollback also failed: {cleanup}') from primary
        raise
    return {'mode': 'software', 'uplink': links[0], 'host_representor': links[1], 'tc_preference': int(PREFERENCE), 'offload': 'skip_hw'}
