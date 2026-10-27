#!/usr/bin/env bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0

set -euo pipefail

: "${VM_LIBRARY_TEST_VM_BINARY:?VM_LIBRARY_TEST_VM_BINARY is required}"
: "${VM_LIBRARY_TEST_STATE_DIR:?VM_LIBRARY_TEST_STATE_DIR is required}"
: "${VM_LIBRARY_TEST_HELPERS:?VM_LIBRARY_TEST_HELPERS is required}"

# shellcheck source=/dev/null
. "$VM_LIBRARY_TEST_HELPERS"

vm() {
  "$VM_LIBRARY_TEST_VM_BINARY" --state-dir "$VM_LIBRARY_TEST_STATE_DIR" "$@"
}

library_test_task 'validate ARM64 NVLink switch image layers' \
  validate_library_image_layers library/nvswitch-arm64:latest 2 'ARM64 NVLink switch image'
library_test_task 'validate ARM64 NVLink switch services' vm shell nvswitch -- sudo bash -ceu '
  test "$(uname -m)" = aarch64
  test -x /usr/local/libexec/nvos-sim
  ! command -v podman >/dev/null
  systemctl is-active --quiet nvos-sim.service
  systemctl is-enabled --quiet nvos-sim.service
  test -d /var/lib/nvos-sim
  test -S /run/nvos-sim/control.sock
  sshd -T -C user=admin,host=localhost,addr=127.0.0.1 | grep -qx "forcecommand /usr/local/libexec/nvos-login"
  curl --fail --silent --show-error --insecure --user admin:admin \
    https://127.0.0.1/nvue_v1/platform/chassis-location | grep -q "\"tray-index\":\"0\""
  test "$(curl --silent --output /dev/null --write-out "%{http_code}" --insecure \
    https://127.0.0.1/nvue_v1/system)" = 401
  sudo -u admin nv show cluster | grep -q "\"state\": \"disabled\""
'
