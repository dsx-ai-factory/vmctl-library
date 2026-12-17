#!/usr/bin/env python3
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
import json,pathlib,subprocess,time
out=pathlib.Path('/tmp/weave-host-evidence');out.mkdir(exist_ok=True)
root=pathlib.Path('/run/systemd/network');root.mkdir(exist_ok=True)
links=[]
for i in range(2):
 mac=f'02:00:00:49:0{i+1}:01';vrf=f'rail0-swp{i}'
 name=next(p.name for p in pathlib.Path('/sys/class/net').iterdir() if (p/'address').read_text().strip()==mac)
 links.append(name)
 (root/f'05-weave-vrf-{i}.network').write_text(f'[Match]\nName={vrf}\n[Network]\nConfigureWithoutCarrier=yes\n')
 (root/f'05-weave-{i}.netdev').write_text(f'[NetDev]\nName={vrf}\nKind=vrf\n[VRF]\nTable={100+i}\n')
 (root/f'05-weave-{i}.network').write_text(f'[Match]\nMACAddress={mac}\n[Link]\nMTUBytes=9216\n[Network]\nVRF={vrf}\nDHCP=ipv4\nLinkLocalAddressing=no\nIPv6AcceptRA=no\n[DHCPv4]\nUseRoutes=true\nUseDNS=false\nUseMTU=false\nRouteTable={100+i}\n')
subprocess.run(['networkctl','reload'],check=True)
for name in links:subprocess.run(['networkctl','reconfigure',name],check=True)
for _ in range(60):
 data=[json.loads(subprocess.check_output(['ip','-j','-4','addr','show','dev',name])) for name in links]
 if all(d and any(a['family']=='inet' and a['local'].startswith('172.') and a['prefixlen']==31 for a in d[0]['addr_info']) for d in data):break
 time.sleep(1)
else:
 (out/'failed-addresses.json').write_text(json.dumps(data,indent=2));raise RuntimeError('Host PFs did not receive overlay /31 DHCP leases')
(out/'addresses.json').write_text(json.dumps(data,indent=2)+'\n')
routes=[json.loads(subprocess.check_output(['ip','-j','-4','route','show','table',str(100+i)])) for i in range(2)]
(out/'routes.json').write_text(json.dumps(routes,indent=2)+'\n')
print('WEAVE_HOST_DHCP_LEASES_PASSED')
