# SPDX-License-Identifier: MIT
"""Read-only capture of original iperf JSON and live meter statistics."""
from pathlib import Path
import subprocess
import time
import sys
import re

v = ['/home/vm/src/vmctl/build/bin/vm', '--state-dir', '/home/vm/suite-state']
labels = sys.argv[1:]
assert labels and all(re.fullmatch(r't092-[-a-zA-Z0-9_]+', label) for label in labels)
deadline = time.monotonic() + 900
while time.monotonic() < deadline:
    paths = [Path('/home/vm/case-evidence') / label for label in labels]
    if all((p / 'result.json').exists() for p in paths):
        break
    for p in paths:
        if not p.exists() or (p / 'result.json').exists():
            continue
        code = "from pathlib import Path; import json; p=Path('/tmp/iperf3_client_log.json'); s=p.read_text() if p.exists() else ''; j=json.loads(s) if s else {}; print(s if j.get('end',{}).get('sum_received') else '',end='')"
        data = subprocess.run(v + ['shell', 'suite-a', '--', 'sudo', 'python3', '-c', code], capture_output=True, timeout=10)
        if data.returncode == 0 and data.stdout:
            (p / 'original-iperf-client.json').write_bytes(data.stdout)
        stats = subprocess.run(v + ['shell', 'suite-a-dpu', '--', 'sudo', 'ovs-ofctl', '-O', 'OpenFlow13', 'meter-stats', 'br-phy2'], capture_output=True, timeout=10)
        if stats.returncode == 0 and (b'meter=' in stats.stdout or b'meter:' in stats.stdout):
            with (p / 'observed-meter-stats.log').open('ab') as f:
                f.write(('sample_unix=' + str(time.time()) + '\n').encode() + stats.stdout)
    time.sleep(2)
