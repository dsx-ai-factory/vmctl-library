# SPDX-License-Identifier: MIT
"""Read-only snapshots of upstream traffic logs, meter statistics and resize coverage."""
from pathlib import Path
import subprocess,json,time,re,sys
label=sys.argv[1];assert re.fullmatch(r't090-[-a-zA-Z0-9_]+',label)
v=['/home/vm/src/vmctl/build/bin/vm','--state-dir','/home/vm/suite-state'];o=Path('/home/vm/case-evidence')/label
code="""import subprocess,json
from pathlib import Path
out={}
for p in ['/tmp/perf_server','/tmp/perf_client']:
 f=Path(p)
 if f.exists():out[p]=f.read_text(errors='replace')
print(json.dumps(out))
"""
end=time.monotonic()+900
while time.monotonic()<end and not (o/'result.json').exists():
 if o.exists():
  for n in ['suite-a','suite-b','suite-a-dpu']:
   args=['python3','-c',code] if not n.endswith('dpu') else ['bash','-c','ovs-appctl coverage/read-counter doca_pipe_resize; ovs-ofctl -O OpenFlow13 meter-stats br-phy; ovs-ofctl -O OpenFlow13 meter-stats br-phy-2; ovs-appctl dpctl/dump-flows -m']
   try:
    p=subprocess.run(v+['shell',n,'--','sudo']+args,capture_output=True,timeout=10)
    with (o/'read-only-observer.jsonl').open('a') as f:f.write(json.dumps({'time_unix':time.time(),'node':n,'exit_code':p.returncode,'stdout':p.stdout.decode(errors='replace'),'stderr':p.stderr.decode(errors='replace')})+'\n')
   except subprocess.TimeoutExpired:pass
 time.sleep(2)
