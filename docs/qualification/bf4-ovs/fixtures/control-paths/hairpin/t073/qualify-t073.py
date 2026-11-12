from pathlib import Path
import subprocess,json,re

def check(label):
 p=Path('/home/vm/case-evidence')/label;r=json.loads((p/'result.json').read_text());s=(p/'test.log').read_text()
 assert r['acceptance']=='accepted_throughput_failure' and r['originalAssertionsPreserved'] and r['fixturePostHealthy'],r
 assert not re.search(r'Error attaching device|command takes at most|Failed to add ingress qdisc|does not exist|Cannot find device',s),label
 print('FUNCTIONALLY_QUALIFIED',label,flush=True)
subprocess.run(['python3','/home/vm/configure-t073-wire.py','apply','/home/vm/t073-wire-learning-off'],check=True)
name='test-ovs-dpdk-hairpin-pf-2-pf-basic.sh'
subprocess.run(['python3','/home/vm/run-t073-wire.py',name,'t073-wire-off1'],check=True);check('t073-wire-off1')
for name,label in [(name,'t073-wire-off-repeat'),('test-ovs-dpdk-hairpin-multiport-esw-mode.sh','t072-after-t073')]:
 subprocess.run(['python3','/home/vm/run-control-case.py',name,label],check=True);check(label)
subprocess.run(['python3','/home/vm/probe-final-fixture.py','t073-wire-final'],check=True)
print('T073_QUALIFICATION_COMPLETE',flush=True)
