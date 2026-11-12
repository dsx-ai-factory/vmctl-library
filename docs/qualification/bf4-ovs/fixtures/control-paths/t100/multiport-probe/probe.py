#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
"""Run in the retained outer VM, after the original test has completed."""
import json
import subprocess
from pathlib import Path

out = Path('/home/vm/case-evidence/t100-multiport-probe2')
out.mkdir(parents=True, exist_ok=False)
base = ['/home/vm/src/vmctl/build/bin/vm', '--state-dir', '/home/vm/suite-state', 'shell', 'suite-a-dpu', '--', 'sudo']
records = []
def run(label, command):
    result = subprocess.run(base + ['bash', '-c', command], text=True, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, timeout=60)
    records.append(dict(label=label, command=command, exit_code=result.returncode, output=result.stdout))
    (out / 'commands.json').write_text(json.dumps(records, indent=2) + '\n')
    print(label, result.returncode, result.stdout, flush=True)

snapshot = '''devlink dev param show pci/0000:08:00.0 name esw_multiport
 devlink dev param show pci/0000:08:00.1 name esw_multiport
 rdma link show | grep -E 'netdev (p0|p1|eth0|eth2) '
 for p in p0 p1 eth0 eth2; do echo "$p switch_id"; cat /sys/class/net/$p/phys_switch_id; done
 for pf in 0 1; do for op in CREATE_LAG CREATE_VPORT_LAG; do
   echo "PF$pf $op"; cat /sys/kernel/debug/mlx5/0000:08:00.$pf/commands/$op/n; done; done'''
try:
    run('before', snapshot)
    run('allocation', 'mlxconfig -d 0000:08:00.0 q LAG_RESOURCE_ALLOCATION')
    for pf in (0, 1):
        run(f'enable-pf{pf}', f'devlink dev param set pci/0000:08:00.{pf} name esw_multiport value true cmode runtime')
    run('both-requested', snapshot)
finally:
    for pf in (1, 0):
        run(f'restore-pf{pf}', f'devlink dev param set pci/0000:08:00.{pf} name esw_multiport value false cmode runtime')
    run('restored', snapshot)
