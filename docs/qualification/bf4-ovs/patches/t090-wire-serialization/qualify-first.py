from pathlib import Path
import subprocess,json,time
v=['/home/vm/src/vmctl/build/bin/vm','--state-dir','/home/vm/suite-state']
u=Path('/home/vm/update-evidence/t090-fix1/result.json')
end=time.monotonic()+600
while not u.exists() and time.monotonic()<end:time.sleep(2)
assert u.exists(),'device update still incomplete'
print(u.read_text(),flush=True)
for script,operation,label in [('configure-t071-wire.py','apply','t090-fix1-pf1-wire'),('configure-t073-wire.py','apply','t090-fix1-pf0-wire'),('configure-t083-lldp-wire.py','apply','t090-fix1-lldp-wire')]:
 subprocess.run(['python3','/home/vm/'+script,operation,'/home/vm/'+label],check=True)
subprocess.run(['python3','/home/vm/run-control-case.py','test-ovs-dpdk-meter-resize-tcp-2-switches.sh','t090-fix1'],check=True)
