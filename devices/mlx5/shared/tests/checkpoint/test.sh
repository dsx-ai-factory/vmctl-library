#!/usr/bin/env bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
set -euo pipefail
fixture=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
: "${VM_CHECKPOINT_TEST_OUTPUT:?set a new private evidence directory}"
mkdir -m 0700 "$VM_CHECKPOINT_TEST_OUTPUT"
out=$(cd -- "$VM_CHECKPOINT_TEST_OUTPUT" && pwd)
cleanup() {
  result=$?
  trap - EXIT
  vm stack down --force nico-checkpoint-mp || result=1
  exit "$result"
}
trap cleanup EXIT
vm stack up -f "$fixture/stack.yaml"
vm shell nico-checkpoint-mp-node -- mkdir -p /tmp/checkpoint-sf
vm cp "$fixture/create.py" nico-checkpoint-mp-node:/tmp/checkpoint-sf/create.py
vm cp "$fixture/guest.py" nico-checkpoint-mp-node:/tmp/checkpoint-sf/guest.py
vm shell nico-checkpoint-mp-node -- sudo python3 /tmp/checkpoint-sf/guest.py program
vm shell nico-checkpoint-mp-node -- cat /proc/sys/kernel/random/boot_id > "$out/boot-before.txt"
vm shell nico-checkpoint-mp-node -- sh -ceu 'printf sf-checkpoint-proof > /dev/shm/checkpoint-proof'
vm stack snapshot nico-checkpoint-mp --output "$out/snapshot" --insecure
vm stack down --force nico-checkpoint-mp
vm stack restore "$out/snapshot"
vm shell nico-checkpoint-mp-node -- cat /proc/sys/kernel/random/boot_id > "$out/boot-after.txt"
cmp "$out/boot-before.txt" "$out/boot-after.txt"
vm shell nico-checkpoint-mp-node -- sh -ceu 'test "$(cat /dev/shm/checkpoint-proof)" = sf-checkpoint-proof'
vm shell nico-checkpoint-mp-node -- sudo python3 /tmp/checkpoint-sf/guest.py check
