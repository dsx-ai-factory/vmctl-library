# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
import json, pathlib, subprocess, sys
root=pathlib.Path('/tmp/checkpoint-sf')
def run(*args):return subprocess.check_output(args,text=True)
if sys.argv[1]=='program':
 saved=[]
 devices=sorted(p for p in json.loads(run('devlink','-j','dev','show'))['dev'] if p.startswith('pci/'))
 assert len(devices)==6,devices
 for pci in devices:
  run('devlink','dev','param','set',pci,'name','flow_steering_mode','value','dmfs','cmode','runtime')
  run('devlink','dev','eswitch','set',pci,'mode','switchdev')
 for pci in devices:
  run('devlink','dev','param','set',pci,'name','esw_multiport','value','true','cmode','runtime')
 for index,pci in enumerate(devices):
  mac='02:00:00:77:01:%02x'%(index+1)
  sf=json.loads(run('python3',str(root/'create.py'),pci,'101',mac))
  sf.update(pci=pci,mac=mac)
  run('ip','link','set',sf['netdev'],'up')
  sf['ifindex']=int((pathlib.Path('/sys/class/net')/sf['netdev']/'ifindex').read_text())
  saved.append(sf)
 (root/'saved.json').write_text(json.dumps(saved))
 print(json.dumps(saved,indent=2))
elif sys.argv[1]=='check':
 saved=json.loads((root/'saved.json').read_text())
 ports=json.loads(run('devlink','-j','port','show'))['port']
 for sf in saved:
  assert ports[sf['port']]['function']['state']=='active',ports[sf['port']]
  net=pathlib.Path('/sys/class/net')/sf['netdev']
  assert net.exists() and int((net/'ifindex').read_text())==sf['ifindex']
  assert (net/'address').read_text().strip()==sf['mac']
  run('devlink','dev','param','show',sf['pci'],'name','esw_multiport')
  new=json.loads(run('python3',str(root/'create.py'),sf['pci'],'102',sf['mac'][:-2]+'%02x'%(int(sf['mac'][-2:],16)+16)))
  assert new['netdev']!=sf['netdev'] and net.exists()
 print('PASS: six multiport manager functions retained SF identities and can create new tenants')
