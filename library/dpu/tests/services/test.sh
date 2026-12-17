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

library_test_task 'validate DPU image layers' \
  validate_library_image_layers library/dpu:latest 2 'DPU image'
library_test_task 'wait for DPU SSH-over-vsock service' \
  wait_for_guest_service dpu vm-vsock-ssh.service
library_test_task 'wait for DPU container runtime' \
  wait_for_guest_service dpu containerd.service
library_test_task 'validate DPU software and configuration' vm shell dpu -- sh -ceu '
  . /etc/os-release
  test "$VERSION_ID" = 24.04
  test "$(uname -m)" = aarch64
  expected_kernel=$(sed -n "s/^kernel=//p" /usr/share/vm/dpu-driver)
  test "$(uname -r)" = "$expected_kernel"
  case "$(modinfo -F filename mlx5_core)" in
    */updates/dkms/*) ;;
    *) echo "DPU booted the stock mlx5 driver" >&2; exit 1 ;;
  esac
  expected_driver=$(sed -n "s/^driver=//p" /usr/share/vm/dpu-driver)
  test "$expected_driver" = 2610.0.77-1
  for package in mlnx-ofed-kernel-dkms mlnx-ofed-kernel-utils; do
    test "$(dpkg-query -W -f="\${Version}" "$package")" = "$expected_driver"
  done
  # Software SFs and native DOCA telemetry need these kernel interfaces.
  modinfo rdma_rxe >/dev/null
  test ! -d /sys/module/mlx5_ib
  . /etc/infiniband/openib.conf
  test "$MLX5_LOAD" = no
  modprobe -n -v mlx5_ib | grep -F "install /bin/false" >/dev/null
  systemctl is-enabled --quiet vm-dpu-mst.service
  test -d /sys/class/fwctl
  test "$(cat /usr/share/vm/dpu-runtime)" = native-v1
  command -v ovs-vsctl
  command -v openssl
  command -v kubeadm
  command -v kubelet
  command -v containerd
  test -x /usr/bin/flint
  /usr/bin/flint -v
  test ! -e /usr/local/bin/flint
  test ! -e /usr/local/bin/nico-hardware-shim
  test ! -e /usr/local/bin/mlx5-backend
  test ! -e /opt/mlx5-ovs
  test ! -e /usr/src/mlx5-packet-dma-1.0
  test ! -e /dev/mst/mt41692_pciconf0
  systemctl cat nico-local-native-network.service nico-local-hardware-init.service \
    nico-local-dpf-media-seed.service nico-local-firmware-status.service >/dev/null
  systemctl is-enabled --quiet nico-local-native-network.service
  systemctl is-enabled --quiet nico-local-dpf-media-seed.service
  test "$(dpkg-query -W -f="\${Version}" doca-openvswitch-switch)" = 3.4.0040-1.2604086
  test -x /usr/local/libexec/nico-local-native-ovs
  test -x /usr/local/libexec/run-nico-dpu-scout
  test -e /usr/lib/aarch64-linux-gnu/libtss2-esys.so.0
  test -e /usr/lib/aarch64-linux-gnu/libtss2-tctildr.so.0
'
