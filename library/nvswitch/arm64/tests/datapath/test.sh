#!/usr/bin/env bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0
#
# NMX-C partitions decide which GPUs reach each other over NVLink. GPUs with
# the same module number share a subnet, so only the switch's partition
# bridges can separate them. Each GPU has its own link to the switch.

set -euo pipefail

: "${VM_LIBRARY_TEST_VM_BINARY:?VM_LIBRARY_TEST_VM_BINARY is required}"
: "${VM_LIBRARY_TEST_STATE_DIR:?VM_LIBRARY_TEST_STATE_DIR is required}"
: "${VM_LIBRARY_TEST_HELPERS:?VM_LIBRARY_TEST_HELPERS is required}"

# shellcheck source=/dev/null
. "$VM_LIBRARY_TEST_HELPERS"

vm() {
  "$VM_LIBRARY_TEST_VM_BINARY" --state-dir "$VM_LIBRARY_TEST_STATE_DIR" "$@"
}

# GPU interfaces on a compute tray: gpu<m> is the NIC on GPU m's own link,
# MAC 02:72:00:0<tray>:0<m>:02, with 10.72.<m>.<tray+1>.
configure_tray() {
  local tray=$1
  vm shell "tray-$tray" -- sudo sh -ceu "
    for module in 1 2; do
      mac=02:72:00:0$tray:0\$module:02
      link=\$(ip -o link | awk -v mac=\$mac '\$0 ~ mac {sub(\":\", \"\", \$2); print \$2; exit}')
      test -n \"\$link\"
      if [ \"\$link\" != gpu\$module ]; then
        ip link set \"\$link\" down
        ip link set \"\$link\" name gpu\$module
      fi
      ip addr replace 10.72.\$module.$((tray + 1))/24 dev gpu\$module
      ip link set gpu\$module up
    done
  "
}

# Admin access to the switch's NVOS.
nvue() {
  local method=$1 path=$2 body=${3:-}
  vm shell nvswitch -- curl --fail --silent --show-error --insecure --user admin:admin \
    --request "$method" --header 'content-type: application/json' \
    ${body:+--data "$body"} "https://127.0.0.1/nvue_v1$path"
}

enable_controller() {
  vm shell nvswitch -- sudo -u admin sh -ceu 'nv set cluster state enabled && nv config apply -y'
  nvue POST /cluster/apps/nmx-controller/manager \
    '{"@update":{"state":"start","parameters":{"state":"enabled"}}}' >/dev/null
  for _ in $(seq 30); do
    if vm shell nvswitch -- sudo nmxc list >/dev/null 2>&1; then
      return 0
    fi
    sleep 1
  done
  return 1
}

nmxc() {
  vm shell nvswitch -- sudo nmxc "$@"
}

# reaches <tray> <module> <peer address>: one ping out the GPU's interface.
reaches() {
  vm shell "tray-$1" -- ping -c 2 -W 1 -I "gpu$2" "$3" >/dev/null 2>&1
}

expect_reach() {
  local attempt
  for attempt in $(seq 20); do
    if reaches "$@"; then
      return 0
    fi
    sleep 1
  done
  printf 'tray %s gpu%s cannot reach %s\n' "$@" >&2
  return 1
}

expect_isolated() {
  sleep 3
  if reaches "$@"; then
    printf 'tray %s gpu%s still reaches %s\n' "$@" >&2
    return 1
  fi
}

default_partition_connects_every_gpu() {
  nmxc list | grep -q $'^32766\tDefault\t'
  expect_reach 0 1 10.72.1.2
  expect_reach 0 2 10.72.2.2
}

repartition() {
  nmxc delete 32766
  nmxc create pair-1 0x0a00000000000001 0x0a00000000000101
  nmxc create alone-a 0x0a00000000000002
  nmxc create alone-b 0x0a00000000000102
  nmxc list
}

partitions_isolate_gpus() {
  expect_reach 0 1 10.72.1.2
  expect_isolated 0 2 10.72.2.2
}

deleting_a_partition_disconnects_its_gpus() {
  local id
  id=$(nmxc list | awk -F '\t' '$2 == "pair-1" {print $1}')
  nmxc delete "$id"
  expect_isolated 0 1 10.72.1.2
}

switch_reports_partitions() {
  vm shell nvswitch -- sudo -u admin nv show sdn partition | grep -q '"name": "alone-a"'
  vm shell nvswitch -- ip -o link show master nvpart"$(nmxc list | awk -F '\t' '$2 == "alone-a" {print $1}')" \
    | grep -q 'nvl0g2'
}

library_test_task 'configure tray 0 GPU links' configure_tray 0
library_test_task 'configure tray 1 GPU links' configure_tray 1
library_test_task 'enable the NMX controller' enable_controller
library_test_task 'default partition connects every GPU' default_partition_connects_every_gpu
library_test_task 'repartition the domain' repartition
library_test_task 'partitions isolate GPUs' partitions_isolate_gpus
library_test_task 'switch reports partitions and bridges' switch_reports_partitions
library_test_task 'deleting a partition disconnects its GPUs' deleting_a_partition_disconnects_its_gpus
