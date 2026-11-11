from pathlib import Path
import subprocess,time
while not Path('/home/vm/case-evidence/ct-vlan/result.json').exists():time.sleep(2)
commands=[['python3','/home/vm/update-existing.py','localhost/bf4-ovs-suite:next-base','vlan-old-control'],['python3','/home/vm/run-case.py','test-ovs-dpdk-vlan-pop-push.sh','vlan-old-current-kernel'],['python3','/home/vm/update-existing.py','localhost/bf4-ovs-suite:vlan-fix1','vlan-final-restored'],['python3','/home/vm/run-case.py','test-ovs-dpdk-vlan-pop-push.sh','vlan-fixed-current-kernel']]
for cmd in commands:
 print('START',cmd[-1],flush=True)
 subprocess.run(cmd,check=True)
