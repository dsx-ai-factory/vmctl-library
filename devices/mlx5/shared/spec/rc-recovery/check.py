#!/usr/bin/env python3
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
"""Run finite safety/liveness checks and require known-bad models to fail."""
import argparse
import hashlib
import json
import pathlib
import re
import subprocess
import tempfile

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument('--jar', type=pathlib.Path, required=True)
parser.add_argument('--output', type=pathlib.Path, required=True)
args = parser.parse_args()
jar = args.jar.resolve(strict=True)
output = args.output.resolve()
output.mkdir(parents=True, exist_ok=True)
root = pathlib.Path(__file__).resolve().parent
results = {'jar_sha256': hashlib.sha256(jar.read_bytes()).hexdigest(), 'runs': []}
for config, module, expected_failure in [
    ('RCRecovery', 'RCRecovery', None), ('Wide', 'RCRecovery', None),
    ('BadAck', 'RCRecovery', 'AckNoHole'), ('BadReplay', 'RCRecovery', 'OrderedDMA'),
    ('Lifetime', 'Lifetime', None), ('BadReuse', 'Lifetime', 'NoOldConnectionDMA'),
]:
    with tempfile.TemporaryDirectory(prefix='rc-tlc-') as state:
        command = ['java', '-XX:+UseParallelGC', '-Xmx2g', '-cp', str(jar),
                   'tlc2.TLC', '-workers', '1', '-metadir', state,
                   '-config', config + '.cfg', module + '.tla']
        result = subprocess.run(command, cwd=root, capture_output=True, text=True, timeout=180)
    log = result.stdout + result.stderr
    (output / (config + '.log')).write_text(log)
    if expected_failure:
        good = result.returncode != 0 and f'Invariant {expected_failure} is violated' in log
    else:
        good = result.returncode == 0 and 'Model checking completed. No error has been found.' in log
    rows = re.findall(r'(\d+) states generated, (\d+) distinct states found, (\d+) states left on queue', log)
    row = {'config': config, 'expected_violation': expected_failure, 'exit': result.returncode,
           'state_counts': rows[-1] if rows else None, 'passed': good}
    results['runs'].append(row)
    print(row, flush=True)
    if not good:
        raise SystemExit(f'Unexpected TLC result; inspect {output / (config + ".log")}')
results['source_sha256'] = {p.name: hashlib.sha256(p.read_bytes()).hexdigest()
                           for p in root.iterdir() if p.suffix in ('.tla', '.cfg')}
(output / 'results.json').write_text(json.dumps(results, indent=2) + '\n')
