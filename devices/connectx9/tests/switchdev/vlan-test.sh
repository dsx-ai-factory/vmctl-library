#!/bin/bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
set -euo pipefail
prefix=${CX9_TEST_PREFIX:-cx9-switchdev}
out=${1:?provide evidence directory}
mkdir -p "$out"
control() { vm shell "$prefix-control" -- sudo "$@" </dev/null; }
rules_changed=false
host_address=false
cleanup() {
 result=$?
 trap - EXIT
 if $rules_changed; then
  control tc qdisc del dev ens18np0 clsact || result=1
  control tc qdisc del dev ens18nc1pf0 clsact || result=1
  control bash /tmp/forward.sh hardware || result=1
 fi
 if $host_address; then
  vm shell "$prefix-host" -- sudo ip address del 198.18.51.1/24 dev ens18np0 </dev/null || result=1
 fi
 vm shell "$prefix-peer" -- sudo ip link del cx9v123 </dev/null || result=1
 exit "$result"
}
vm shell "$prefix-peer" -- sudo ip link add link ens18np0 name cx9v123 type vlan id 123 </dev/null
trap cleanup EXIT
vm shell "$prefix-peer" -- sudo ip link set cx9v123 up </dev/null
vm shell "$prefix-peer" -- sudo ip address add 198.18.51.2/24 dev cx9v123 </dev/null
vm shell "$prefix-host" -- sudo ip address add 198.18.51.1/24 dev ens18np0 </dev/null
host_address=true
rules_changed=true
control tc filter del dev ens18np0 ingress
control tc filter del dev ens18nc1pf0 ingress
control tc filter add dev ens18np0 ingress protocol 802.1Q pref 1 flower skip_sw vlan_id 123 action vlan pop action mirred egress redirect dev ens18nc1pf0
control tc filter add dev ens18nc1pf0 ingress protocol all pref 1 flower skip_sw action vlan push id 123 protocol 802.1Q priority 5 action mirred egress redirect dev ens18np0
vm shell "$prefix-host" -- ping -I 198.18.51.1 -c 5 -W 1 198.18.51.2 </dev/null > "$out/ping.txt" 2>&1
control tc -s filter show dev ens18np0 ingress > "$out/pop-rule.txt"
control tc -s filter show dev ens18nc1pf0 ingress > "$out/push-rule.txt"
vm shell "$prefix-peer" -- ip -s link show dev cx9v123 </dev/null > "$out/peer-vlan.txt"
echo 'PASS: stock hardware VLAN push/pop reaches peer VLAN interface'
