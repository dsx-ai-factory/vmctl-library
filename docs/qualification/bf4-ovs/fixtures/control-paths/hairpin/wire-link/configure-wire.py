#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
"""Configure retained BF4 PF1's two-endpoint bridge as a transparent wire.

Run on the outer lab VM. Preserve learning/flood flags for explicit restoration.
This fixture operation does not update device packages or upstream test sources.
"""
from pathlib import Path
import argparse,json,subprocess
p=argparse.ArgumentParser(description=__doc__)
p.add_argument('operation',choices=['apply','restore','inspect'])
p.add_argument('evidence',type=Path)
a=p.parse_args();a.evidence.mkdir(parents=True,exist_ok=False)
v=['/home/vm/src/vmctl/build/bin/vm','--state-dir','/home/vm/suite-state']
def run(cmd):return subprocess.check_output(cmd,text=True)
ports=[]
for name in ['suite-a-dpu','suite-b-dpu']:
 info=json.loads(run(v+['inspect',name]));nic=next(n for n in info['runtime']['nics'] if n['slot']==17)
 ports.append({'node':name,'tap':nic['tap'],'pid':nic['namespace_pid'],'network_id':nic['network_id']})
assert len({x['network_id'] for x in ports})==1 and len({x['pid'] for x in ports})==1
prefix=['sudo','-n','nsenter','-t',str(ports[0]['pid']),'-n']
def snapshot():return {k:json.loads(run(prefix+['bridge','-j']+cmd)) for k,cmd in [('ports',['-d','link','show']),('fdb',['fdb','show'])]}
before=snapshot();assert {x['ifname'] for x in before['ports']}=={x['tap'] for x in ports},'Data link is not exactly two endpoints'
(a.evidence/'before.json').write_text(json.dumps({'attachments':ports,**before},indent=2)+'\n')
if a.operation!='inspect':
 for x in before['ports']:
  # The normal retained lab has learning and flooding enabled. Restore that
  # explicit baseline only; apply preserves its original values in before.json.
  subprocess.run(prefix+['bridge','link','set','dev',x['ifname'],'learning','off' if a.operation=='apply' else 'on','flood','on'],check=True)
  subprocess.run(prefix+['bridge','fdb','flush','dev',x['ifname'],'master','dynamic'],check=True)
after=snapshot();(a.evidence/'after.json').write_text(json.dumps(after,indent=2)+'\n')
print(json.dumps({'operation':a.operation,'ports':[x['tap'] for x in ports],'learning':[x['learning'] for x in after['ports']]}),flush=True)
