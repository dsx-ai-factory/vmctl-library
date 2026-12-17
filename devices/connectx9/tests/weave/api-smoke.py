#!/usr/bin/env python3
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
import json, pathlib, subprocess, time
out=pathlib.Path('/tmp/weave-api-evidence');out.mkdir(exist_ok=False)
def run(*cmd):
 p=subprocess.run(cmd,text=True,stdout=subprocess.PIPE,stderr=subprocess.PIPE,timeout=30)
 return p
def vpc(name,*args,success=True, error=None):
 p=run('podman','exec','weave-flow','/vpcctl',*args)
 (out/(name+'.stdout')).write_text(p.stdout);(out/(name+'.stderr')).write_text(p.stderr)
 if success:
  assert p.returncode==0,(name,p.stdout,p.stderr)
  return json.loads(p.stdout)
 assert p.returncode!=0,(name,'unexpected success')
 assert error and error in p.stdout+p.stderr,(name,p.stdout,p.stderr)
def ready(name,obj,key):
 assert obj[key]['status']['state']['phase']=='PHASE_READY',(name,obj)
for i in range(30):
 p=run('podman','exec','weave-flow','/vpcctl','list-vnet')
 if p.returncode==0: break
 time.sleep(1)
else: raise RuntimeError('NetworkIsolation service did not become ready')
ports=json.loads(subprocess.check_output(['devlink','-j','port','show']))['port']
reps=[next(v['netdev'] for k,v in ports.items() if k.startswith(f'pci/0000:0{sw+1}:00.0/') and v.get('external') and v.get('pfnum')==0) for sw in range(2)]
for i,rep in enumerate(reps):
 vn=f'native-vnet-{i}'; att=f'native-pf-{i}'
 ready(vn,vpc(f'create-vnet-{i}','create-vnet','--id',vn,'--subnet-v4','172.16.0.0/12','--vni',str(100+i)),'virtualNetwork')
 vpc(f'duplicate-vnet-{i}','create-vnet','--id',vn,'--subnet-v4','172.16.0.0/12','--vni',str(100+i),success=False,error='AlreadyExists')
 ready(att,vpc(f'create-pf-{i}','create-attachment','--id',att,'--vnet-id',vn,'--type','pf','--rep',rep),'virtualNetworkAttachment')
 vpc(f'delete-in-use-{i}','delete-vnet','--id',vn,success=False,error='FailedPrecondition')
vpc('list-vnets','list-vnet');vpc('list-attachments','list-attachment')
for i in range(2):
 vpc(f'delete-pf-{i}','delete-attachment','--id',f'native-pf-{i}')
 vpc(f'delete-vnet-{i}','delete-vnet','--id',f'native-vnet-{i}')
assert not vpc('empty-vnets','list-vnet').get('virtualNetworks')
assert not vpc('empty-attachments','list-attachment').get('virtualNetworkAttachments')
(out/'result.json').write_text(json.dumps({'serviceAPILifecycle':True,'pfAttachmentsBothRails':True,'duplicateRejected':True,'inUseDeletionRejected':True,'fullWeavePhysicalSuitePassed':False},indent=2)+'\n')
print('WEAVE_API_LIFECYCLE_PASSED')
