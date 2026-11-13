from pathlib import Path
import json,subprocess

def case(name,label,expect):
 subprocess.run(['python3','/home/vm/run-control-case.py',name,label],check=True)
 r=json.loads((Path('/home/vm/case-evidence')/label/'result.json').read_text())
 assert r['acceptance']==expect and r['originalAssertionsPreserved'] and r['fixturePostHealthy'],r
 if expect=='fail':assert 'ERROR: ping failed' in r['errors'],r
 print('EXPECTED',label,expect,flush=True)
name='test-ovs-dpdk-hairpin-multiport-esw-mode-p1-2-p1.sh'
subprocess.run(['python3','/home/vm/configure-t071-wire.py','restore','/home/vm/t071-wire-learning-on-control'],check=True)
case(name,'t071-wire-on-control','fail')
subprocess.run(['python3','/home/vm/configure-t071-wire.py','apply','/home/vm/t071-wire-learning-off2'],check=True)
case(name,'t071-wire-off2','accepted_throughput_failure')
case('test-ovs-dpdk-multiport-esw-inverse.sh','t100-after-t071-wire','accepted_throughput_failure')
subprocess.run(['python3','/home/vm/probe-final-fixture.py','t071-wire-final'],check=True)
print('T071_WIRE_QUALIFICATION_COMPLETE',flush=True)
