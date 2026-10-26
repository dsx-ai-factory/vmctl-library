#!/usr/bin/env bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0
#
# Drives the switch tray with the real Rack Management Service, through the
# operations NICo's rack and switch controllers request: placement lookup,
# certificate configuration (lab mode), fabric manager configuration, fabric
# status and NVOS password rotation.

set -euo pipefail

: "${VM_LIBRARY_TEST_VM_BINARY:?VM_LIBRARY_TEST_VM_BINARY is required}"
: "${VM_LIBRARY_TEST_STATE_DIR:?VM_LIBRARY_TEST_STATE_DIR is required}"
: "${VM_LIBRARY_TEST_HELPERS:?VM_LIBRARY_TEST_HELPERS is required}"

# shellcheck source=/dev/null
. "$VM_LIBRARY_TEST_HELPERS"

readonly SWITCH_IP=192.168.71.10
readonly TOPOLOGY=gb200_nvl72r1_c2g4_topology
readonly ROTATED_PASSWORD=Nvos-R0tated

vm() {
  "$VM_LIBRARY_TEST_VM_BINARY" --state-dir "$VM_LIBRARY_TEST_STATE_DIR" "$@"
}

# Runs the RMS test client in the harness VM against its local RMS.
rms_client() {
  vm shell rms -- rack_manager_client 127.0.0.1 8801 --insecure "$@"
}

# Writes the direct-switch target CSV with the given NVOS password.
write_targets() {
  vm shell rms -- sh -ceu "printf '%s\n' 'nvswitch-1,rack-1,$SWITCH_IP,443,admin,$1' >/tmp/targets.csv"
}

# Polls a job until it completes; fails on a failed job or timeout.
wait_for_job() {
  local job_id=$1 status deadline=$((SECONDS + 600))
  while (( SECONDS < deadline )); do
    status=$(rms_client job_status "$job_id" --include-child-job-states 2>&1 || true)
    if grep -q 'JOB_EXECUTION_STATE_FAILED' <<<"$status"; then
      printf '%s\n' "$status" >&2
      return 1
    fi
    if grep -q '^State: JOB_EXECUTION_STATE_COMPLETED' <<<"$status" \
        && ! grep -qE 'JOB_EXECUTION_STATE_(QUEUED|RUNNING)' <<<"$status"; then
      return 0
    fi
    sleep 3
  done
  printf 'job %s did not finish\n%s\n' "$job_id" "$status" >&2
  return 1
}

job_id() {
  sed -n -E 's/^(Parent )?Job ID: ([^ ]+)$/\2/p; s/.*job_id: ([^ ]+)$/\1/p' | head -n 1
}

check_device_info() {
  local info
  info=$(rms_client switch device_info_batch /tmp/targets.csv)
  printf '%s\n' "$info"
  # The batch call succeeds even when a node fails, so check the row itself.
  grep -q 'Failed: 0' <<<"$info"
  grep -Eq 'nvswitch-1[^0-9]+1823224012[^0-9]+19[^0-9]+0([^0-9]|$)' <<<"$info"
}

configure_certificates() {
  local output job
  output=$(rms_client switch configure_certificate /tmp/targets.csv \
    --service nvue-api --service scale-up-fabric-manager)
  printf '%s\n' "$output"
  job=$(job_id <<<"$output")
  [[ -n "$job" ]]
  wait_for_job "$job"
}

configure_fabric() {
  local output job
  output=$(rms_client switch nvlink_configure /tmp/targets.csv "$TOPOLOGY")
  printf '%s\n' "$output"
  job=$(job_id <<<"$output")
  [[ -n "$job" ]]
  wait_for_job "$job"
}

check_fabric_status() {
  local status
  status=$(rms_client switch fabric_status /tmp/targets.csv)
  printf '%s\n' "$status"
  grep -q "$TOPOLOGY" <<<"$status"
}

check_switch_configured() {
  vm shell nvswitch -- sudo -u admin nv show cluster apps nmx-controller \
    | grep -q '"addition-info": "CONTROL_PLANE_STATE_CONFIGURED"'
  vm shell nvswitch -- sudo -u admin nv show cluster apps nmx-controller manager \
    | grep -q '"state": "enabled"'
}

rotate_password() {
  local output job
  output=$(rms_client update_switch_system_password /tmp/targets.csv admin "$ROTATED_PASSWORD")
  printf '%s\n' "$output"
  job=$(job_id <<<"$output")
  [[ -n "$job" ]]
  wait_for_job "$job"
  write_targets "$ROTATED_PASSWORD"
  check_fabric_status
}

library_test_task 'reach RMS from the harness' rms_client version
library_test_task 'write switch targets' write_targets Nvos-Adm1n
library_test_task 'read switch placement through RMS' check_device_info
library_test_task 'configure switch certificates in lab mode' configure_certificates
library_test_task 'configure the scale-up fabric manager' configure_fabric
library_test_task 'read the scale-up fabric status' check_fabric_status
library_test_task 'confirm the switch control plane is configured' check_switch_configured
library_test_task 'rotate the NVOS admin password' rotate_password
