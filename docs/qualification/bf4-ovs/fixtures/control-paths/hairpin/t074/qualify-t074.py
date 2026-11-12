from pathlib import Path
import subprocess,json,re
p=Path('/home/vm/case-evidence/t074-owner1-repeat-ct');r=json.loads((p/'result.json').read_text());assert r['acceptance']=='accepted_throughput_failure' and r['observedOffload']['ctBiDirConnections']>=5 and r['observedOffload']['ctEstablishedRulePackets']>0
for name,label,expect in [('test-ovs-dpdk-ct-tcp-no-ethdev.sh','t028-after-t074','pass'),('test-ovs-dpdk-hairpin-pf-2-pf-basic.sh','t073-after-t074','accepted_throughput_failure')]:
 subprocess.run(['python3','/home/vm/run-control-case.py',name,label],check=True)
 p=Path('/home/vm/case-evidence')/label;r=json.loads((p/'result.json').read_text());s=(p/'test.log').read_text()
 assert r['acceptance']==expect and r['originalAssertionsPreserved'] and r['fixturePostHealthy'],r
 assert not re.search(r'Error attaching device|command takes at most|Failed to add ingress qdisc|does not exist|Cannot find device',s),label
 print('REGRESSION_QUALIFIED',label,expect,flush=True)
subprocess.run(['python3','/home/vm/probe-final-fixture.py','t074-owner1-final'],check=True)
print('T074_QUALIFICATION_COMPLETE',flush=True)
