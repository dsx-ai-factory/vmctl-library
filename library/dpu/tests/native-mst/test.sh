#!/usr/bin/env bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
set -euo pipefail
: "${VM_LIBRARY_TEST_VM_BINARY:?VM_LIBRARY_TEST_VM_BINARY is required}"
: "${VM_LIBRARY_TEST_STATE_DIR:?VM_LIBRARY_TEST_STATE_DIR is required}"
: "${VM_LIBRARY_TEST_HELPERS:?VM_LIBRARY_TEST_HELPERS is required}"
# shellcheck source=/dev/null
. "$VM_LIBRARY_TEST_HELPERS"
vm() {
  "$VM_LIBRARY_TEST_VM_BINARY" --state-dir "$VM_LIBRARY_TEST_STATE_DIR" "$@"
}
library_test_task 'wait for native DPU MST setup' \
  wait_for_guest_service dpu vm-dpu-mst.service
library_test_task 'validate Ethernet-only native DPU management' vm shell dpu -- sudo sh -ceu '
  test -x /usr/sbin/mlxdevm
  PATH=/usr/sbin:/usr/bin:/sbin:/bin mlxdevm -V
  mlxdevm --json port show
  test -d /sys/module/mlx5_core
  test ! -d /sys/module/mlx5_ib
  . /etc/infiniband/openib.conf
  test "$MLX5_LOAD" = no
  # MFT 4.38 names the two character devices after the modeled PCI ID.
  for function in 0 1; do
    pci=/sys/bus/pci/devices/0000:01:00.$function
    test "$(cat "$pci/vendor")" = 0x15b3
    test "$(cat "$pci/device")" = 0xa2dc
    test "$(basename "$(readlink -f "$pci/driver")")" = mlx5_core
    node=/dev/mst/mt41692_pciconf0
    if [ "$function" = 1 ]; then node=$node.1; fi
    test -c "$node"
    mlxconfig -d "$node" -e query NUM_OF_VFS SRIOV_EN INTERNAL_CPU_MODEL
    mlxprivhost -d "$node" query
  done
'
