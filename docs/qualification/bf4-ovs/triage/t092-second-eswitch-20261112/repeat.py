from pathlib import Path
import subprocess,json,time
p=Path('/home/vm/case-evidence/t092-current/result.json')
end=time.monotonic()+600
while not p.exists() and time.monotonic()<end:time.sleep(2)
assert p.exists()
r=json.loads(p.read_text());assert r['status']=='pass' and r['fixturePostHealthy'] and r['originalAssertionsPreserved'],r
assert '3ae3905df3cf6a32' in r['deviceLibrary'],r
subprocess.run(['python3','/home/vm/run-control-case.py','test-ovs-dpdk-meter-two-esw.sh','t092-repeat'],check=True)
