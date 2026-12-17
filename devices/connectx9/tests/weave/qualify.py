#!/usr/bin/env python3
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
import argparse,ipaddress,json,pathlib,subprocess,time
parser=argparse.ArgumentParser()
parser.add_argument('--ssh-host',help='optional SSH host running vm')
parser.add_argument('--output',required=True)
args=parser.parse_args()
out=pathlib.Path(args.output);out.mkdir()
command_prefix=['ssh','-n',args.ssh_host] if args.ssh_host else []
gateways={}
def call(vm,cmd,check=True):
 p=subprocess.run(command_prefix+['vm','shell',vm,'--','sudo',*cmd],text=True,capture_output=True,timeout=45)
 if check:assert p.returncode==0,(cmd,p.stdout,p.stderr)
 return p
dpu='weave-native-services-dpu';host='weave-native-services-host'
def vpc(name,*a,check=True):
 p=call(dpu,['podman','exec','weave-flow','/vpcctl',*a],check)
 (out/(name+'.json')).write_text(p.stdout)
 return json.loads(p.stdout) if p.returncode==0 else None
def ping(i,name,expect,size=56):
 gw=gateways[i]
 p=call(host,['ip','vrf','exec',f'rail0-swp{i}','ping','-n','-M','do','-s',str(size),'-c','3','-W','2',gw],check=False)
 (out/(name+'.log')).write_text(p.stdout+p.stderr)
 import re
 m=re.search(r'(\d+) packets transmitted, (\d+) received',p.stdout)
 assert m and int(m[1])==3 and int(m[2])==expect,(name,p.stdout,p.stderr)
def xplane_ready():
 p=call(dpu,['ovs-ofctl','dump-groups','br-xplane'],check=False)
 return p.returncode==0 and p.stdout.count('type=ff')>=4
assert xplane_ready(),'Xplane fast-failover groups are missing'
# Check real leases and option-121 routes against the service's own attachment status.
for i in range(2):
 att=vpc(f'initial-pf-{i}','get-attachment','--id',f'host-pf-{i}')['virtualNetworkAttachment']
 assert att['status']['state']['phase']=='PHASE_READY'
 expected=att['status']['hostIpv4'];mac=att['spec']['attachmentPf']['pfId']
 gateways[i]=str(ipaddress.ip_address(int(ipaddress.ip_address(expected)) ^ 1))
 links=json.loads(call(host,['ip','-j','link','show']).stdout)
 name=next(x['ifname'] for x in links if x.get('address')==mac)
 addresses=json.loads(call(host,['ip','-j','-4','addr','show','dev',name]).stdout)
 (out/f'addresses-{i}.json').write_text(json.dumps(addresses,indent=2))
 assert any(a['local']==expected and a['prefixlen']==31 for a in addresses[0]['addr_info'])
 routes=json.loads(call(host,['ip','-j','-4','route','show','table',str(100+i)]).stdout)
 (out/f'routes-{i}.json').write_text(json.dumps(routes,indent=2))
 for bits in (13,16):
  prefix=str(ipaddress.ip_network(f'{expected}/{bits}',strict=False))
  assert any(r.get('dst')==prefix and r.get('gateway')==gateways[i] for r in routes),(prefix,routes)
 ping(i,f'positive-{i}',3)
 ping(i,f'jumbo-{i}',3,9188)
assert ipaddress.ip_network(gateways[0]+'/13',strict=False)!=ipaddress.ip_network(gateways[1]+'/13',strict=False),'software planes must use separate address prefixes'
vpc('withdraw-pf-0','delete-attachment','--id','host-pf-0')
call(dpu,['ovs-appctl','revalidator/wait'])
ping(0,'withdrawn-0',0);ping(1,'unaffected-1',3)
rep=next(v['netdev'] for k,v in json.loads(call(dpu,['devlink','-j','port','show']).stdout)['port'].items() if k.startswith('pci/0000:01:00.0/') and v.get('external') and v.get('pfnum')==0)
att=vpc('restore-pf-0','create-attachment','--id','host-pf-0','--vnet-id','host-shared','--type','pf','--rep',rep)
assert att['virtualNetworkAttachment']['status']['state']['phase']=='PHASE_READY'
ping(0,'restored-0',3)
call(dpu,['systemctl','restart','openvswitch-switch'])
for _ in range(30):
 a=call(dpu,['podman','exec','weave-flow','/vpcctl','get-attachment','--id','host-pf-0'],check=False)
 if a.returncode==0 and 'PHASE_READY' in a.stdout:
  p=call(host,['ip','vrf','exec','rail0-swp0','ping','-n','-c','1','-W','1',gateways[0]],check=False)
  if p.returncode==0 and xplane_ready():break
 time.sleep(1)
else:raise RuntimeError('OVS restart did not recover gateway reachability')
for i in range(2):
 ping(i,f'ovs-recovered-{i}',3)
 ping(i,f'ovs-recovered-jumbo-{i}',3,9188)
for name,cmd in [('offloaded',['ovs-appctl','dpctl/dump-flows','-m']),('interfaces',['ovs-vsctl','--format=json','--columns=name,ofport,error,mtu,statistics','list','Interface']),('xplane-flows',['ovs-ofctl','dump-flows','br-xplane']),('xplane-groups',['ovs-ofctl','dump-groups','br-xplane'])]:
 (out/(name+'.txt')).write_text(call(dpu,cmd).stdout)
(out/'result.json').write_text(json.dumps({'dhcpLeasesBothRails':True,'dhcpRoutesBothRails':True,'gatewayPingsBothRails':True,'jumbo9216BothRails':True,'attachmentWithdrawalIsolation':True,'attachmentRecovery':True,'ovsRestartRecoveryBothRails':True,'xplaneRestartRecovery':True,'fullWeavePhysicalSuitePassed':False},indent=2)+'\n')
print('WEAVE_HOST_DHCP_ROUTES_ISOLATION_AND_RECOVERY_PASSED')
