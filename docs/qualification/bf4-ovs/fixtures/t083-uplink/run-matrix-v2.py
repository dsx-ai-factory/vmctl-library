#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
"""Run unchanged LLDP test with passive captures on both virtual-wire ends."""
from pathlib import Path
import json
import signal
import subprocess

v = ['/home/vm/src/vmctl/build/bin/vm', '--state-dir', '/home/vm/suite-state']
root = Path('/home/vm/fixture-checks/t083-uplink-matrix-v2')
root.mkdir(exist_ok=False)
ports = []
for node in ['suite-a-dpu', 'suite-b-dpu']:
    info = json.loads(subprocess.check_output(v + ['inspect', node]))
    nic = next(n for n in info['runtime']['nics'] if n['slot'] == 16)
    ports.append({'node': node, **nic})
assert len({p['namespace_pid'] for p in ports}) == 1
assert len({p['network_id'] for p in ports}) == 1
prefix = ['sudo', '-n', 'nsenter', '-t', str(ports[0]['namespace_pid']), '-n']
def snapshot():
    return json.loads(subprocess.check_output(prefix + ['ip', '-j', '-d', 'link', 'show']))
before = snapshot()
bridge = next(x for x in before if x.get('linkinfo', {}).get('info_kind') == 'bridge')
assert {x['ifname'] for x in before if x.get('master') == bridge['ifname']} == {p['tap'] for p in ports}
assert int(bridge['linkinfo']['info_data']['group_fwd_mask'], 0) == 16384
(root / 'before.json').write_text(json.dumps({'attachments': ports, 'links': before}, indent=2)+'\n')
for label, mask, profile in [('t083-uplink-native-v2', 16384, 'native'), ('t083-uplink-scapy25-blocked-v2', 0, 'scapy25'), ('t083-uplink-scapy25-v2', 16384, 'scapy25'), ('t083-uplink-scapy25-repeat-v2', 16384, 'scapy25')]:
    out = root / label
    out.mkdir()
    subprocess.run(prefix + ['ip', 'link', 'set', 'dev', bridge['ifname'], 'type', 'bridge', 'group_fwd_mask', str(mask)], check=True)
    (out / 'links.json').write_text(json.dumps(snapshot(), indent=2)+'\n')
    captures = []
    for port in ports:
        log = (out / (port['node']+'.capture.log')).open('wb')
        process = subprocess.Popen(prefix + ['tcpdump', '-p', '-U', '-n', '-i', port['tap'], '-w', str(out / (port['node']+'.pcap')), 'ether', 'proto', '0x88cc'], stdout=log, stderr=subprocess.STDOUT)
        captures.append((process, log))
    try:
        with (out / 'runner.log').open('wb') as log:
            subprocess.run(['python3', '/home/vm/run-t083-uplink.py', 'test-ovs-dpdk-lldp.sh', label, profile], stdout=log, stderr=subprocess.STDOUT, check=True)
    finally:
        for process, log in captures:
            process.send_signal(signal.SIGINT)
            process.wait(timeout=10)
            log.close()
    for port in ports:
        decoded = subprocess.check_output(['sudo', 'tcpdump', '-nn', '-e', '-r', str(out / (port['node']+'.pcap'))], stderr=subprocess.STDOUT)
        (out / (port['node']+'.decoded.txt')).write_bytes(decoded)
    print(label, (Path('/home/vm/case-evidence')/label/'result.json').read_text(), flush=True)
(root / 'after.json').write_text(json.dumps(snapshot(), indent=2)+'\n')
