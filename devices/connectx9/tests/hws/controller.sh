#!/usr/bin/env bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
set -euo pipefail
modprobe mlx5_ib
devlink dev eswitch set pci/0000:01:00.0 mode switchdev
sysctl -w vm.nr_hugepages=256
ovs-vsctl --timeout=10 --no-wait set Open_vSwitch . \
 other_config:doca-init=true other_config:hw-offload=true \
 other_config:hw-offload-ct-size=0 other_config:flow-limit=128 \
 other_config:dpdk-max-memzones=50000
systemctl restart openvswitch-switch
[[ $(ovs-vsctl --timeout=20 get Open_vSwitch . doca_initialized) == true ]]
ovs-vsctl --timeout=30 add-br br-hws-probe -- set Bridge br-hws-probe datapath_type=netdev other_config:hwaddr=02:00:00:09:70:81
ovs-vsctl --timeout=60 add-port br-hws-probe ens18np0 -- set Interface ens18np0 type=dpdk
python3 - <<'PY'
import json, subprocess
result = json.loads(subprocess.check_output([
    'ovs-vsctl', '--format=json', '--columns=name,ofport,error',
    'list', 'Interface', 'ens18np0']))
print(json.dumps(result))
row = result['data'][0]
assert row[1] == 1 and row[2] == ['set', []], result
PY
ovs-ofctl add-flow br-hws-probe 'priority=100,in_port=LOCAL,actions=output:1'
ovs-ofctl add-flow br-hws-probe 'priority=100,in_port=1,actions=LOCAL'
ip address replace 198.18.70.1/24 dev br-hws-probe
ip link set br-hws-probe up
printf 'CX9_DOCA_HWS_PORT_INITIALIZED\n'
