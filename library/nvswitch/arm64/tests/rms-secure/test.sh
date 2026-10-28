#!/usr/bin/env bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0
#
# Drives the switch tray with the real Rack Management Service in secure
# mode: RMS installs and binds certificates for NVUE and the NMX controller,
# after which every NVUE and NMX-C exchange uses mutual TLS. Disabling mTLS
# returns the tray to server-only TLS.

set -euo pipefail

: "${VM_LIBRARY_TEST_VM_BINARY:?VM_LIBRARY_TEST_VM_BINARY is required}"
: "${VM_LIBRARY_TEST_STATE_DIR:?VM_LIBRARY_TEST_STATE_DIR is required}"
: "${VM_LIBRARY_TEST_HELPERS:?VM_LIBRARY_TEST_HELPERS is required}"

# shellcheck source=/dev/null
. "$VM_LIBRARY_TEST_HELPERS"
# shellcheck source=../rms-harness/test-lib.sh
. "$(dirname -- "${BASH_SOURCE[0]}")/../rms-harness/test-lib.sh"

# Whether NVUE answers a client that presents no certificate.
nvue_answers_without_client_certificate() {
  vm shell nvswitch -- curl --silent --insecure --output /dev/null --max-time 10 \
    --user "admin:$1" https://127.0.0.1/nvue_v1/system
}

check_switch_requires_client_certificates() {
  local api
  api=$(vm shell nvswitch -- sudo -u admin nv show system api)
  printf '%s\n' "$api"
  grep -q '"certificate": "rms-lab-cert-' <<<"$api"
  vm shell nvswitch -- sudo -u admin nv show system api mtls | grep -q '"ca-certificate": "rms-lab-ca-'
  vm shell nvswitch -- sudo -u admin nv show cluster apps nmx-controller manager \
    | grep -q '"encryption": "mtls"'
  if nvue_answers_without_client_certificate "$ADMIN_PASSWORD"; then
    echo 'NVUE answered a client without a certificate' >&2
    return 1
  fi
}

disable_mtls() {
  rms_client switch disable_mtls /tmp/targets.csv --service nvue-api --service scale-up-fabric-manager
  vm shell nvswitch -- sudo -u admin nv show cluster apps nmx-controller manager \
    | grep -q '"encryption": "disabled"'
  nvue_answers_without_client_certificate "$ROTATED_PASSWORD"
}

library_test_task 'reach RMS from the harness' rms_client version
library_test_task 'write switch targets' write_targets "$ADMIN_PASSWORD"
library_test_task 'install and bind switch certificates' configure_certificates
library_test_task 'switch requires client certificates' check_switch_requires_client_certificates
library_test_task 'read switch placement over mTLS' check_device_info
library_test_task 'configure the scale-up fabric manager over mTLS' configure_fabric
library_test_task 'read the scale-up fabric status over mTLS' check_fabric_status
library_test_task 'confirm the switch control plane is configured' check_switch_configured
library_test_task 'rotate the NVOS admin password over mTLS' rotate_password
library_test_task 'disable switch mTLS' disable_mtls
