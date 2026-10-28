#!/usr/bin/env bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0
#
# The tray's BMC presents what NICo's site explorer classifies as an NVLink
# switch tray, and its Redfish reset power-cycles the NVOS VM, which comes
# back serving NVOS.

set -euo pipefail

: "${VM_LIBRARY_TEST_VM_BINARY:?VM_LIBRARY_TEST_VM_BINARY is required}"
: "${VM_LIBRARY_TEST_STATE_DIR:?VM_LIBRARY_TEST_STATE_DIR is required}"
: "${VM_LIBRARY_TEST_HELPERS:?VM_LIBRARY_TEST_HELPERS is required}"

# shellcheck source=/dev/null
. "$VM_LIBRARY_TEST_HELPERS"

readonly REDFISH=https://127.0.0.1/redfish/v1

vm() {
  "$VM_LIBRARY_TEST_VM_BINARY" --state-dir "$VM_LIBRARY_TEST_STATE_DIR" "$@"
}

redfish() {
  vm shell bmc -- curl --fail --silent --show-error --insecure --user root:redfish "$REDFISH$1"
}

check_switch_identity() {
  local chassis switch_chassis eeprom
  chassis=$(redfish /Chassis)
  printf '%s\n' "$chassis"
  grep -q '/redfish/v1/Chassis/MGX_NVSwitch_0"' <<<"$chassis"
  switch_chassis=$(redfish /Chassis/MGX_NVSwitch_0)
  printf '%s\n' "$switch_chassis"
  grep -Eq '"SerialNumber": ?"MT[0-9a-fA-F]{12}"' <<<"$switch_chassis"
  eeprom=$(redfish /Chassis/BMC_eeprom)
  grep -Eq '"Model": ?"P3809"' <<<"$eeprom"
}

check_switch_powered_on() {
  redfish /Systems/System_0 | grep -Eq '"PowerState": ?"On"'
}

boot_id() {
  vm shell nvswitch -- cat /proc/sys/kernel/random/boot_id
}

power_cycle_switch() {
  local before current deadline
  before=$(boot_id)
  vm shell bmc -- curl --fail --silent --show-error --insecure --user root:redfish \
    --request POST --header 'content-type: application/json' \
    --data '{"ResetType":"ForceRestart"}' \
    "$REDFISH/Systems/System_0/Actions/ComputerSystem.Reset" >/dev/null
  deadline=$((SECONDS + 600))
  while (( SECONDS < deadline )); do
    if current=$(library_test_vm_with_timeout 10 shell nvswitch -- \
        cat /proc/sys/kernel/random/boot_id 2>/dev/null) \
        && [[ -n "$current" && "$current" != "$before" ]]; then
      break
    fi
    sleep 2
  done
  [[ -n "${current:-}" && "$current" != "$before" ]]
  for _ in $(seq 120); do
    if vm shell nvswitch -- curl --silent --insecure --output /dev/null \
        https://127.0.0.1/nvue_v1/system 2>/dev/null; then
      return 0
    fi
    sleep 2
  done
  echo 'NVOS did not come back after the power cycle' >&2
  return 1
}

library_test_task 'BMC presents an NVLink switch tray' check_switch_identity
library_test_task 'switch is powered on' check_switch_powered_on
library_test_task 'BMC reset power-cycles the switch' power_cycle_switch
