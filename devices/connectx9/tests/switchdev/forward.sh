#!/bin/bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
set -euo pipefail
mode=${1:-software}
operation=${2:-setup}
case $operation in setup|restore) ;; *) exit 1;; esac
if [[ $mode == ovs ]]; then
 if [[ $operation == setup ]]; then
  ovs-vsctl --if-exists del-br br0
  ovs-vsctl add-br br0
  ovs-vsctl add-port br0 ens18np0
  ovs-vsctl set Interface ens18np0 mtu_request=4096
  ethtool -K ens18np0 hw-tc-offload on
  ip link set ens18np0 mtu 4096 up
 fi
 ovs-vsctl add-port br0 ens18nc1pf0
 ovs-vsctl set Interface ens18nc1pf0 mtu_request=4096
 ethtool -K ens18nc1pf0 hw-tc-offload on
 ip link set ens18nc1pf0 mtu 4096 up
 ip link set br0 up
 ovs-vsctl show
 exit 0
fi
if [[ $mode == bridge ]]; then
 if [[ $operation == setup ]]; then
  if [[ ! -d /sys/class/net/br0 ]]; then ip link add br0 type bridge; fi
  ip link set ens18np0 mtu 4096 master br0 up
 fi
 ip link set ens18nc1pf0 mtu 4096 master br0 up
 ip link set br0 up
 bridge link show
 exit 0
fi
case $mode in
 software) classifier=(matchall skip_hw) ;;
 hardware) classifier=(flower skip_sw) ;;
 *) echo 'forward mode must be software, hardware, bridge or ovs' >&2; exit 1 ;;
esac
if [[ $operation == setup ]]; then
 ip link set ens18np0 mtu 4096 up
 ip link set ens18nc1pf0 mtu 4096 up
 for iface in ens18np0 ens18nc1pf0; do
  if [[ $mode == hardware ]]; then ethtool -K "$iface" hw-tc-offload on; fi
  tc qdisc add dev "$iface" clsact
 done
 tc filter add dev ens18np0 ingress protocol all pref 1 "${classifier[@]}" action mirred egress redirect dev ens18nc1pf0
fi
tc filter add dev ens18nc1pf0 ingress protocol all pref 1 "${classifier[@]}" action mirred egress redirect dev ens18np0
