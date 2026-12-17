#!/usr/bin/env bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
set -euo pipefail
fixture=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
out=$(realpath -m "${1:?provide a new evidence directory outside the checkout}")
for name in cx9-hws-probe-control cx9-hws-probe-peer; do
 if vm inspect "$name" >/dev/null 2>&1; then
  echo "Probe refuses to reuse existing VM $name" >&2
  exit 1
 fi
done
[[ ! -e $out ]] || { echo "Evidence directory already exists: $out" >&2; exit 1; }
mkdir -p "$out"
control() { vm shell cx9-hws-probe-control -- sudo "$@" </dev/null; }
peer() { vm shell cx9-hws-probe-peer -- sudo "$@" </dev/null; }
cleanup() {
 result=$?
 trap - EXIT
 for name in cx9-hws-probe-control cx9-hws-probe-peer; do
  vm inspect "$name" > "$out/$name-inspect.json" 2>&1 || true
  timeout 15 vm shell "$name" -- sudo dmesg > "$out/$name-dmesg.txt" 2>&1 || true
 done
 timeout 15 vm shell cx9-hws-probe-control -- sudo cat /var/log/openvswitch/ovs-vswitchd.log > "$out/ovs-vswitchd.log" 2>&1 || true
 vm stack down --force -f "$fixture/probe.yaml" || result=1
 exit "$result"
}
trap cleanup EXIT
python3 "$fixture/../../../../scripts/stage-connectx9.py"
vm stack up -f "$fixture/probe.yaml"
vm cp "$fixture/../xplane/install-ovs.sh" cx9-hws-probe-control:/tmp/cx9-hws-install.sh
control bash /tmp/cx9-hws-install.sh > "$out/install-controller.log" 2>&1
vm cp "$fixture/peer.sh" cx9-hws-probe-peer:/tmp/cx9-hws-peer.sh
peer bash /tmp/cx9-hws-peer.sh > "$out/install-peer.log" 2>&1
vm cp "$fixture/controller.sh" cx9-hws-probe-control:/tmp/cx9-hws-controller.sh
control bash /tmp/cx9-hws-controller.sh > "$out/controller.log" 2>&1
control ping -I br-hws-probe -c 5 -W 2 198.18.70.2 > "$out/positive.log" 2>&1
control ovs-ofctl add-flow br-hws-probe 'priority=200,in_port=1,actions=drop'
set +e
control ping -I br-hws-probe -c 3 -W 1 198.18.70.2 > "$out/withdrawn.log" 2>&1
result=$?
set -e
[[ $result == 1 ]]
control ovs-ofctl --strict del-flows br-hws-probe 'priority=200,in_port=1'
control ping -I br-hws-probe -c 5 -W 2 198.18.70.2 > "$out/restored.log" 2>&1
peer ip link set ens18np0 mtu 9000
control ovs-vsctl --timeout=60 set Interface ens18np0 mtu_request=9000
# DOCA's shared miss queues retain their original buffer size until restart.
control systemctl restart openvswitch-switch
[[ $(control ovs-vsctl --timeout=30 get Open_vSwitch . doca_initialized) == true ]]
[[ $(control ovs-vsctl --timeout=30 get Interface ens18np0 error) == '[]' ]]
control ovs-ofctl add-flow br-hws-probe 'priority=100,in_port=LOCAL,actions=output:1'
control ovs-ofctl add-flow br-hws-probe 'priority=100,in_port=1,actions=LOCAL'
control ip address replace 198.18.70.1/24 dev br-hws-probe
control ip link set br-hws-probe mtu 9000 up
for size in 2000 8000; do
 control ping -I br-hws-probe -M do -s "$size" -c 3 -W 2 198.18.70.2 > "$out/ping-$size.log" 2>&1
done
control ovs-vsctl --format=json --columns=name,ofport,error,mtu list Interface > "$out/interfaces.json"
control ovs-ofctl dump-flows br-hws-probe > "$out/openflow.txt"
control ovs-appctl dpctl/dump-flows -m > "$out/datapath.txt"
printf 'CX9_DOCA_HWS_PACKET_WITHDRAWAL_RECOVERY_PASSED\n'
