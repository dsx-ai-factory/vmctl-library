from pathlib import Path
import subprocess,json,time
root=Path('/home/vm/case-evidence')
def verify(label):
 r=json.loads((root/label/'result.json').read_text())
 assert r['acceptance'] in ['pass','accepted_throughput_failure'],r
 assert r['fixturePostHealthy'] and r['resetExitCodes']==[0]*4 and r['originalAssertionsPreserved'],r
 assert '3ae3905d' in r['deviceLibrary'],r
 print('qualified '+label+': '+r['acceptance'],flush=True)
p=root/'t090-fix1/result.json'
end=time.monotonic()+500
while not p.exists() and time.monotonic()<end:time.sleep(2)
assert p.exists()
verify('t090-fix1')
for script,label in [('test-ovs-dpdk-meter-resize-tcp-2-switches.sh','t090-fix1-repeat'),('test-ovs-dpdk-hairpin-multiport-esw-mode.sh','t071-after-t090-fix1'),('test-ovs-dpdk-meter-multi.sh','t088-after-t090-fix1')]:
 subprocess.run(['python3','/home/vm/run-control-case.py',script,label],check=True)
 verify(label)
