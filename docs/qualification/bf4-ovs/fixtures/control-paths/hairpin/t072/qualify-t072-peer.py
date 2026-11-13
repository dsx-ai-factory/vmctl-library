from pathlib import Path
import subprocess,json,re
for name,label,expected in [('test-ovs-dpdk-hairpin-multiport-esw-mode.sh','t072-peer2-repeat','accepted_throughput_failure'),('test-ovs-dpdk-illegal-offload-flow.sh','t079-after-t072-peer2','pass'),('test-ovs-dpdk-hairpin-multiport-esw-mode-p1-2-p1.sh','t071-after-t072-peer2','accepted_throughput_failure')]:
 subprocess.run(['python3','/home/vm/run-control-case.py',name,label],check=True)
 p=Path('/home/vm/case-evidence')/label;r=json.loads((p/'result.json').read_text());text=(p/'test.log').read_text()
 assert r['acceptance']==expected and r['originalAssertionsPreserved'] and r['fixturePostHealthy'],r
 assert not re.search(r'Error attaching device|command takes at most|Failed to add ingress qdisc|does not exist|Cannot find device',text),(label,'cleanup/setup diagnostic')
 print('QUALIFIED',label,expected,flush=True)
subprocess.run(['python3','/home/vm/probe-final-fixture.py','t072-peer2-final'],check=True)
print('T072_QUALIFICATION_COMPLETE',flush=True)
