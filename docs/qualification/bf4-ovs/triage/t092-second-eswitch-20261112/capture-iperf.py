# SPDX-License-Identifier: MIT
"""Hold a read-only descriptor so upstream unlink cannot race collection."""
from pathlib import Path
import subprocess,json
code="""from pathlib import Path
import time,json,sys
p=Path('/tmp/iperf3_client_log.json')
end=time.monotonic()+150
f=None
while time.monotonic()<end:
 if f is None:
  try:f=p.open('rb')
  except FileNotFoundError:time.sleep(.05);continue
 f.seek(0);raw=f.read()
 try:j=json.loads(raw)
 except (json.JSONDecodeError,UnicodeDecodeError):j={}
 if j.get('end',{}).get('sum_received'):
  sys.stdout.buffer.write(raw);sys.stdout.buffer.flush();break
 time.sleep(.05)
else:raise SystemExit('No completed original iperf JSON observed')
"""
v=['/home/vm/src/vmctl/build/bin/vm','--state-dir','/home/vm/suite-state']
r=subprocess.run(v+['shell','suite-a','--','sudo','python3','-c',code],capture_output=True,timeout=170)
p=Path('/home/vm/case-evidence/t092-repeat')
(p/'iperf-descriptor-capture.log').write_bytes(r.stderr)
assert r.returncode==0,(r.returncode,r.stderr)
j=json.loads(r.stdout);assert j['end']['sum_received']['bytes']>0
(p/'original-iperf-client-held.json').write_bytes(r.stdout)
print('Captured original JSON through read-only descriptor')
