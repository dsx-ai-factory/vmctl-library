#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
"""Apply LLDP forwarding only to the retained PF0 two-endpoint virtual wire."""
from pathlib import Path
import argparse
import json
import subprocess

p = argparse.ArgumentParser(description=__doc__)
p.add_argument('operation', choices=['inspect', 'apply', 'restore'])
p.add_argument('evidence', type=Path)
p.add_argument('--restore-from', type=Path)
a = p.parse_args()
if a.operation == 'restore' and a.restore_from is None:
    p.error('restore requires --restore-from pointing to an earlier before.json')
a.evidence.mkdir(exist_ok=False, parents=True)
v = ['/home/vm/src/vmctl/build/bin/vm', '--state-dir', '/home/vm/suite-state']
ports = []
for node in ['suite-a-dpu', 'suite-b-dpu']:
    info = json.loads(subprocess.check_output(v + ['inspect', node]))
    nic = next(n for n in info['runtime']['nics'] if n['slot'] == 16)
    ports.append({'node': node, **nic})
assert len({n['network_id'] for n in ports}) == 1
assert len({n['namespace_pid'] for n in ports}) == 1
prefix = ['sudo', '-n', 'nsenter', '-t', str(ports[0]['namespace_pid']), '-n']
def snapshot():
    return json.loads(subprocess.check_output(prefix + ['ip', '-j', '-d', 'link', 'show']))
before = snapshot()
bridge = next(n for n in before if n.get('linkinfo', {}).get('info_kind') == 'bridge')
assert {n['ifname'] for n in before if n.get('master') == bridge['ifname']} == {n['tap'] for n in ports}
mask = int(bridge['linkinfo']['info_data']['group_fwd_mask'], 0)
(a.evidence / 'before.json').write_text(json.dumps({'attachments': ports, 'links': before}, indent=2)+'\n')
wanted = mask
if a.operation == 'apply':
    wanted |= 1 << 14
elif a.operation == 'restore':
    original = json.loads(a.restore_from.read_text())
    assert {n['network_id'] for n in original['attachments']} == {n['network_id'] for n in ports}
    original_bridge = next(n for n in original['links'] if n.get('linkinfo', {}).get('info_kind') == 'bridge')
    wanted = int(original_bridge['linkinfo']['info_data']['group_fwd_mask'], 0)
if a.operation != 'inspect':
    subprocess.run(prefix + ['ip', 'link', 'set', 'dev', bridge['ifname'], 'type', 'bridge', 'group_fwd_mask', str(wanted)], check=True)
after = snapshot()
after_bridge = next(n for n in after if n['ifname'] == bridge['ifname'])
assert int(after_bridge['linkinfo']['info_data']['group_fwd_mask'], 0) == wanted
(a.evidence / 'after.json').write_text(json.dumps(after, indent=2)+'\n')
print(json.dumps({'operation': a.operation, 'before_mask': mask, 'after_mask': wanted, 'network_id': ports[0]['network_id']}))
