#!/usr/bin/env bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
set -euo pipefail
fixture=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
out=$(realpath -m "${1:?provide a new evidence directory outside the checkout}")
for name in cx9-sf-probe-control cx9-sf-probe-peer; do
 if vm inspect "$name" >/dev/null 2>&1; then
  echo "Probe refuses to reuse existing VM $name" >&2; exit 1
 fi
done
[[ ! -e $out ]] || { echo "Evidence directory already exists: $out" >&2; exit 1; }
mkdir -p "$out"
control() { vm shell cx9-sf-probe-control -- sudo "$@" </dev/null; }
peer() { vm shell cx9-sf-probe-peer -- sudo "$@" </dev/null; }
cleanup() {
 result=$?
 trap - EXIT
 for name in cx9-sf-probe-control cx9-sf-probe-peer; do
  vm inspect "$name" > "$out/$name-inspect.json" 2>&1 || true
  timeout 15 vm shell "$name" -- sudo dmesg > "$out/$name-dmesg.txt" 2>&1 || true
 done
 timeout 15 vm shell cx9-sf-probe-control -- sudo cat /var/log/openvswitch/ovs-vswitchd.log > "$out/ovs-vswitchd.log" 2>&1 || true
 vm stack down --force -f "$fixture/probe.yaml" || result=1
 exit "$result"
}
trap cleanup EXIT
python3 "$fixture/../../../../scripts/stage-connectx9.py"
vm stack up -f "$fixture/probe.yaml"
vm cp "$fixture/../xplane/install-ovs.sh" cx9-sf-probe-control:/tmp/install-ovs.sh
control bash /tmp/install-ovs.sh > "$out/install-control.log" 2>&1
vm cp "$fixture/../hws/peer.sh" cx9-sf-probe-peer:/tmp/peer.sh
peer bash /tmp/peer.sh > "$out/install-peer.log" 2>&1
peer ip addr replace 198.18.71.2/24 dev ens18np0
control mkdir -p /tmp/mlx5-sf
control chown vm:vm /tmp/mlx5-sf
for name in create.py remove.py qualify.py; do
 vm cp "$fixture/$name" "cx9-sf-probe-control:/tmp/mlx5-sf/$name"
done
control python3 /tmp/mlx5-sf/qualify.py --output /tmp/sf-evidence > "$out/qualification.log" 2>&1
control tar -C /tmp/sf-evidence -cf - . | tar -C "$out" -xf -
