#!/usr/bin/env python3
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
import json,subprocess,pathlib
out=pathlib.Path('/tmp/weave-lease-evidence');out.mkdir()
def vpc(*a):
 p=subprocess.run(['podman','exec','weave-flow','/vpcctl',*a],check=True,capture_output=True,text=True)
 return json.loads(p.stdout)
vnet=vpc('create-vnet','--id','host-shared','--subnet-v4','172.16.0.0/12','--vni','200')
assert vnet['virtualNetwork']['status']['state']['phase']=='PHASE_READY',vnet
ports=json.loads(subprocess.check_output(['devlink','-j','port','show']))['port'];result=[]
for i in range(2):
 p=next(v for k,v in ports.items() if k.startswith(f'pci/0000:0{i+1}:00.0/') and v.get('external') and v.get('pfnum')==0)
 att=vpc('create-attachment','--id',f'host-pf-{i}','--vnet-id','host-shared','--type','pf','--rep',p['netdev'])
 assert att['virtualNetworkAttachment']['status']['state']['phase']=='PHASE_READY',att
 result.append({'rail':i,'mac':p['function']['hw_addr'],'attachment':att})
(out/'attachments.json').write_text(json.dumps(result,indent=2)+'\n')
print(json.dumps(result,indent=2))
