#!/usr/bin/env bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0
#
# Drives the switch tray with the real Rack Management Service in lab mode
# (no switch client mTLS), through the operations NICo's rack and switch
# controllers request: placement lookup, certificate configuration, fabric
# manager configuration, fabric status and NVOS password rotation.

set -euo pipefail

: "${VM_LIBRARY_TEST_VM_BINARY:?VM_LIBRARY_TEST_VM_BINARY is required}"
: "${VM_LIBRARY_TEST_STATE_DIR:?VM_LIBRARY_TEST_STATE_DIR is required}"
: "${VM_LIBRARY_TEST_HELPERS:?VM_LIBRARY_TEST_HELPERS is required}"

# shellcheck source=/dev/null
. "$VM_LIBRARY_TEST_HELPERS"
# shellcheck source=../rms-harness/test-lib.sh
. "$(dirname -- "${BASH_SOURCE[0]}")/../rms-harness/test-lib.sh"

library_test_task 'reach RMS from the harness' rms_client version
library_test_task 'write switch targets' write_targets "$ADMIN_PASSWORD"
library_test_task 'read switch placement through RMS' check_device_info
library_test_task 'configure switch certificates in lab mode' configure_certificates
library_test_task 'configure the scale-up fabric manager' configure_fabric
library_test_task 'read the scale-up fabric status' check_fabric_status
library_test_task 'confirm the switch control plane is configured' check_switch_configured
library_test_task 'rotate the NVOS admin password' rotate_password
