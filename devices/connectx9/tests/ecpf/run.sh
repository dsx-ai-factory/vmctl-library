#!/usr/bin/env bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
set -euo pipefail
fixture=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
evidence=$(realpath -m "${1:?provide an evidence directory outside source}")
mkdir -p "$evidence"
# This fixture needs an ARM64 KVM host, AAVMF, and unused cx9-ecpf-* VM names.
python3 "$fixture/../../../../scripts/stage-connectx9.py"
cleanup() {
 result=$?
 trap - EXIT
 if [[ $result != 0 ]]; then
  # Preserve endpoint state before destructive fixture cleanup. Each read is
  # bounded so an unreachable guest cannot prevent cleanup indefinitely.
  for node in cx9-ecpf-control cx9-ecpf-host cx9-ecpf-peer; do
   timeout 20 vm shell "$node" -- ip -details address show </dev/null > "$evidence/$node-failure-address.txt" 2>&1 || true
   timeout 20 vm shell "$node" -- ip route show </dev/null > "$evidence/$node-failure-route.txt" 2>&1 || true
   timeout 20 vm shell "$node" -- ip neigh show </dev/null > "$evidence/$node-failure-neigh.txt" 2>&1 || true
   timeout 20 vm shell "$node" -- sudo dmesg </dev/null > "$evidence/$node-failure-dmesg.txt" 2>&1 || true
  done
 fi
 vm stack down -f "$fixture/vm.yaml" || result=1
 exit "$result"
}
trap cleanup EXIT
vm stack up -f "$fixture/vm.yaml"
vm cp "$fixture/inventory-setup.sh" cx9-ecpf-control:/tmp/cx9-inventory-setup.sh
vm shell cx9-ecpf-control -- sudo bash /tmp/cx9-inventory-setup.sh </dev/null > "$evidence/inventory-setup.txt" 2>&1 &
pids=("$!")
for pair in cx9-ecpf-host:198.18.50.1 cx9-ecpf-peer:198.18.50.2; do
 node=${pair%:*}; address=${pair#*:}
 vm cp "$fixture/guest-setup.sh" "$node:/tmp/cx9-setup.sh"
 vm cp "$fixture/buffers.sh" "$node:/tmp/cx9-buffers.sh"
 vm shell "$node" -- sudo env CX9_TEST_IP="$address" bash /tmp/cx9-setup.sh </dev/null > "$evidence/$node-setup.txt" 2>&1 &
 pids+=("$!")
done
result=0
for pid in "${pids[@]}"; do wait "$pid" || result=1; done
[[ $result == 0 ]]
python3 "$fixture/topology-test.py" > "$evidence/topology-test.txt"
bash "$fixture/inventory-test.sh" > "$evidence/inventory-test.txt" 2>&1
bash "$fixture/vport-test.sh" "$evidence/vport" > "$evidence/vport-test.txt" 2>&1
bash "$fixture/control-test.sh" > "$evidence/control-test.txt" 2>&1
bash "$fixture/inventory-test.sh" > "$evidence/inventory-after-rebind.txt" 2>&1
bash "$fixture/rdma-test.sh" "$evidence/rdma" > "$evidence/rdma-test.txt" 2>&1
bash "$fixture/disconnect-test.sh" > "$evidence/disconnect-test.txt" 2>&1
for node in cx9-ecpf-control cx9-ecpf-host cx9-ecpf-peer; do
 vm shell "$node" -- sudo lspci -nnk -s 01:00.0 > "$evidence/$node-pci.txt"
 vm shell "$node" -- sudo dmesg > "$evidence/$node-dmesg.txt"
done
echo 'CONNECTX9_ECPF_CONTROL_AND_RDMA_VERIFIED'
