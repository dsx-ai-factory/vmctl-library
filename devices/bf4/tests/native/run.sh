#!/usr/bin/env bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
set -euo pipefail
fixture=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
root=$(cd "$fixture/../../../.." && pwd)
out=$(realpath -m "${1:?provide a new evidence directory outside the checkout}")
for name in bf4-native-probe-dpu bf4-native-probe-peer; do
 if vm inspect "$name" >/dev/null 2>&1; then echo "Existing probe VM: $name" >&2; exit 1; fi
done
[[ ! -e $out ]] || { echo "Existing evidence directory: $out" >&2; exit 1; }
mkdir -p "$out"
dpu() { vm shell bf4-native-probe-dpu -- sudo "$@" </dev/null; }
peer() { vm shell bf4-native-probe-peer -- sudo "$@" </dev/null; }
cleanup() {
 result=$?
 trap - EXIT
 for name in bf4-native-probe-dpu bf4-native-probe-peer; do
  vm inspect "$name" > "$out/$name-inspect.json" 2>&1 || true
  timeout 15 vm shell "$name" -- sudo dmesg > "$out/$name-dmesg.txt" 2>&1 || true
 done
 timeout 15 vm shell bf4-native-probe-dpu -- sudo cat /var/log/openvswitch/ovs-vswitchd.log > "$out/ovs-vswitchd.log" 2>&1 || true
 vm stack down --force -f "$fixture/probe.yaml" || result=1
 exit "$result"
}
trap cleanup EXIT
python3 "$root/scripts/stage-bf4.py"
python3 "$root/scripts/stage-connectx9.py"
vm stack up -f "$fixture/probe.yaml"
dpu apt-get update -qq
dpu env DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends linux-image-7.0.0-42-generic linux-modules-7.0.0-42-generic > "$out/kernel-install.log" 2>&1
vm restart bf4-native-probe-dpu
deadline=$((SECONDS+300))
until dpu true >/dev/null 2>&1; do
 (( SECONDS < deadline )) || { echo 'DPU did not become ready' >&2; exit 1; }
 sleep 2
done
[[ $(dpu uname -r) == 7.0.0-42-generic ]]
dpu lspci -nn -d 15b3: > "$out/pci.txt"
vm cp "$fixture/install-ovs.sh" bf4-native-probe-dpu:/tmp/install-ovs.sh
dpu bash /tmp/install-ovs.sh > "$out/install-doca.log" 2>&1
# The peer fixture has different MACs; install its driver without the HWS probe's identity assertion.
peer apt-get update -qq
kernel=$(peer uname -r)
peer env DEBIAN_FRONTEND=noninteractive apt-get install -y "linux-modules-extra-$kernel" > "$out/install-peer.log" 2>&1
peer modprobe mlx5_ib
peer ip addr replace 198.18.72.2/24 dev ens18np0
peer ip link set ens18np0 up
peer ip addr replace 198.18.73.2/24 dev ens19np0
peer ip link set ens19np0 up
dpu mkdir -p /tmp/mlx5-sf
dpu chown vm:vm /tmp/mlx5-sf
for name in create.py remove.py qualify.py; do
 vm cp "$root/devices/connectx9/tests/sf/$name" "bf4-native-probe-dpu:/tmp/mlx5-sf/$name"
done
for plane in a b; do
 if [[ $plane == a ]]; then pci=pci/0000:01:00.0; uplink=ens18np0; subnet=198.18.72; mac=02:00:00:04:72; else pci=pci/0000:02:00.0; uplink=ens19np1; subnet=198.18.73; mac=02:00:00:04:73; fi
 dpu python3 /tmp/mlx5-sf/qualify.py --pci "$pci" --uplink "$uplink" --subnet "$subnet" --mac-prefix "$mac" --prefix "bf4$plane" --output "/tmp/bf4-$plane-evidence" > "$out/plane-$plane.log" 2>&1
 mkdir "$out/plane-$plane"
 dpu tar -C "/tmp/bf4-$plane-evidence" -cf - . | tar -C "$out/plane-$plane" -xf -
done
