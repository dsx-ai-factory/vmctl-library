#!/bin/bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
set -euo pipefail
sysctl -w vm.nr_hugepages=500
modprobe mlx5_ib
for entry in '01:00.0 A1p0' '01:00.1 A1p1' '02:00.0 A11p0' '02:00.1 A11p1' '03:00.0 p0' '03:00.1 p1'; do
 read -r addr target <<< "$entry"
 devlink dev param set pci/0000:$addr name flow_steering_mode value dmfs cmode runtime
 devlink dev eswitch set pci/0000:$addr mode switchdev
 udevadm settle
 old=$(PCI_ADDR=0000:$addr python3 - <<'PYNET'
import json,subprocess,os,pathlib
ports=json.loads(subprocess.check_output(['devlink','-j','port','show']))['port']
print(next(v['netdev'] for v in ports.values() if v.get('flavour')=='physical' and os.environ['PCI_ADDR'] in str((pathlib.Path('/sys/class/net')/v['netdev']/'device').resolve())))
PYNET
 )
 if [[ $old != "$target" ]]; then ip link set "$old" down; ip link set "$old" name "$target"; fi
 ip link set "$target" mtu 9216 up
done
ovs-vsctl --no-wait set Open_vSwitch . other_config:doca-init=true other_config:hw-offload=true other_config:hw-offload-ct-size=0 other_config:flow-limit=128 other_config:dpdk-max-memzones=50000 other_config:doca-telemetry-ipc=true other_config:doca-telemetry-source-id=xplane other_config:flow-metric-labels='"to_plane,from_plane,device_name,group,plane"'
systemctl restart openvswitch-switch
for br in brcx-r0swp0 brcx-r0swp1 br-xplane br-sfc; do
 ovs-vsctl --may-exist add-br "$br" -- set bridge "$br" datapath_type=netdev
 ip link set "$br" mtu 9216 up
done
for nic in p0 p1; do
 ovs-vsctl --may-exist add-port br-sfc "$nic" -- set Interface "$nic" type=dpdk mtu_request=9216 -- set Port "$nic" external_ids:dpf-type=physical
done
ovs-vsctl set bridge br-xplane fail_mode=secure
ip addr replace 10.49.0.2/24 dev brcx-r0swp0
ip addr replace 10.57.0.2/24 dev brcx-r0swp1
for sw in 0 1; do
 for plane in 0 1; do
  if [[ $sw == 0 ]]; then nic=A1p$plane; else nic=A11p$plane; fi
  ovs-vsctl --may-exist add-port br-xplane "$nic" -- set Interface "$nic" type=dpdk mtu_request=9216 external_ids:xplane=true external_ids:xplane-group-id=rail0swp$sw external_ids:xplane-uplink=true external_ids:xplane-plane-id=$plane
 done
done
mkdir -p /etc/xplane /var/run/xplane /var/run/dpf/weave/grpc /var/lib/dpf/weave/db /var/lib/dpf/weave/flow-controller /var/run/dpf/weave/dhcp /usr/lib64 /opt/mellanox
cat >/etc/xplane/xplane.toml <<'EOF'
[capabilities]
spcx = true
remote_failures = true
mp_pipeline_init = true
dts_telemetry = false
EOF
cat >/var/lib/dpf/weave/flow-controller/underlay-config.yaml <<'EOF'
nicIDType: mac
overlayNetworkPrefixLength: 12
softwarePlaneIDBitLength: 1
railIDBitLength: 3
interfaces:
- pciAddress: '0000:01:00.0'
  underlayInterface: brcx-r0swp0
  overlayDHCPInterface: r0swp0
  dhcpBridgeName: br-dhcp-r0swp0
  dropBridgeName: br-drop-r0swp0
- pciAddress: '0000:02:00.0'
  underlayInterface: brcx-r0swp1
  overlayDHCPInterface: r0swp1
  dhcpBridgeName: br-dhcp-r0swp1
  dropBridgeName: br-drop-r0swp1
EOF
# Same OVS bridge/port contract as upstream DPUServiceInterface reconciliation.
for sw in 0 1; do
 for kind in cx xp; do
  if [[ $kind == cx ]]; then peer=brcx-r0swp$sw; else peer=br-xplane; fi
  a=sfc-$kind-$sw; b=$kind-sfc-$sw
  ovs-vsctl --may-exist add-port br-sfc "$a" -- set Interface "$a" type=patch options:peer="$b"
  ovs-vsctl --may-exist add-port "$peer" "$b" -- set Interface "$b" type=patch options:peer="$a"
  if [[ $kind == xp ]]; then
   ovs-vsctl set Interface "$b" external_ids:xplane=true external_ids:xplane-group-id=rail0swp$sw external_ids:xplane-downlink=patch
  fi
 done
 ovs-vsctl --may-exist add-br br-dhcp-r0swp$sw -- set bridge br-dhcp-r0swp$sw datapath_type=netdev
 python3 /tmp/create.py pci/0000:03:00.0 $((101+sw)) 02:00:00:49:03:$((11+sw)) > /tmp/weave-dhcp-sf-$sw.json
 SFINFO=/tmp/weave-dhcp-sf-$sw.json PLANE=$sw python3 - <<'PYINNER'
import json,os,subprocess
sf=json.load(open(os.environ['SFINFO'])); p=os.environ['PLANE']
def run(*a): subprocess.run(a,check=True)
run('ip','link','set',sf['netdev'],'down')
run('ip','link','set',sf['netdev'],'name','r0swp'+p)
run('ip','link','set','r0swp'+p,'mtu','9216','up')
run('ovs-vsctl','--may-exist','add-port','br-dhcp-r0swp'+p,sf['representor'],'--','set','Interface',sf['representor'],'type=dpdk')
PYINNER
done
# Rebuild shared miss queues and device discovery after SF creation/MTU changes.
systemctl restart openvswitch-switch
python3 - <<'PYPORTS'
import json,subprocess
r=json.loads(subprocess.check_output(['ovs-vsctl','--format=json','--columns=name,ofport,error,mtu,status','list','Interface']))
ports={row[0]:row[1:] for row in r['data']}
names=['A1p0','A1p1','A11p0','A11p1','p0','p1']
names += [json.load(open(f'/tmp/weave-dhcp-sf-{i}.json'))['representor'] for i in range(2)]
for name in names:
 ofport,error,mtu,status=ports[name]
 assert isinstance(ofport,int) and ofport>0 and error==['set',[]] and isinstance(mtu,int) and mtu>=9216,(name,ports[name])
 assert int(dict(status[1]).get('n_rxq','0'))>0,(name,status)
PYPORTS
podman run -d --restart=on-failure --name xplane --privileged --network host -e LOG_DISABLE_FILE=true -v /dev/infiniband:/dev/infiniband -v /var/run/openvswitch:/var/run/openvswitch -v /etc/xplane:/etc/xplane:ro -v /var/run/xplane:/var/run/xplane nvcr.io/nvidia/doca/xplane:3.5.0041 --config /etc/xplane/xplane.toml
podman run -d --restart=on-failure --name weave-dhcp --user 0 --network host --cap-add NET_ADMIN,NET_RAW,NET_BIND_SERVICE -e GRPC_LISTEN_TARGET=unix:///var/run/dpf/weave/grpc/dhcp.sock -v /var/run/dpf/weave/grpc:/var/run/dpf/weave/grpc -v /var/run/dpf/weave/dhcp:/var/run/dpf/weave/dhcp --entrypoint /weave-dhcp-agent nvcr.io/nvidia/doca/weave-system:v26.8.0 --managed-interfaces=r0swp0,r0swp1
podman run -d --restart=on-failure --name weave-flow --user 0 --network host -v /var/run/openvswitch:/var/run/openvswitch -v /etc/openvswitch:/etc/openvswitch -v /var/run/dpf/weave/grpc:/var/run/dpf/weave/grpc -v /var/lib/dpf/weave:/var/lib/dpf/weave -v /usr/lib:/usr/lib -v /usr/lib64:/usr/lib64 -v /usr/bin/ovs-vsctl:/usr/bin/ovs-vsctl -v /usr/bin/ovs-ofctl:/usr/bin/ovs-ofctl -v /usr/bin/ovs-appctl:/usr/bin/ovs-appctl -v /opt/mellanox:/opt/mellanox:ro --entrypoint /weave-flow-controller nvcr.io/nvidia/doca/weave-system:v26.8.0
