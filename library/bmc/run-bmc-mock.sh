#!/bin/sh
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT

set -eu

. /etc/vm/bmc-defaults
. /etc/vm/environment

: "${BMC_MOCK_IMAGE:?BMC_MOCK_IMAGE is required}"
: "${BMC_HARDWARE_PROFILE:?BMC_HARDWARE_PROFILE is required}"
: "${BMC_MACHINE_ROLE:?BMC_MACHINE_ROLE is required}"
: "${BMC_INSTANCE_INDEX:?BMC_INSTANCE_INDEX is required}"
: "${BMC_DPU_BMC_FIRMWARE:?BMC_DPU_BMC_FIRMWARE is required}"
: "${BMC_DPU_UEFI_FIRMWARE:?BMC_DPU_UEFI_FIRMWARE is required}"
: "${BMC_DPU_BSP_FIRMWARE:?BMC_DPU_BSP_FIRMWARE is required}"
: "${BMC_DPU_CEC_FIRMWARE:?BMC_DPU_CEC_FIRMWARE is required}"
: "${BMC_DPU_NIC_FIRMWARE:?BMC_DPU_NIC_FIRMWARE is required}"

BMC_DPU_COUNT=${BMC_DPU_COUNT:-1}
BMC_DPU_INDEX=${BMC_DPU_INDEX:-0}
BMC_PORT=${BMC_PORT:-443}
BMC_HPE_ILO5_LEGACY_GRACEFUL_RESTART=${BMC_HPE_ILO5_LEGACY_GRACEFUL_RESTART:-false}
# The serial a host BMC reports for its host (Redfish system and chassis
# SerialNumber), for example the serial in the VM's SMBIOS. The adapter accepts
# it only for a host BMC with the hpe_proliant_dl380a_gen11 profile. Unset or
# empty passes nothing, which keeps bmc-mock's serial derived from the BMC's
# MAC address.
BMC_CHASSIS_SERIAL=${BMC_CHASSIS_SERIAL:-}

case "$BMC_MOCK_IMAGE" in *[!A-Za-z0-9._:/@-]*|'') echo "invalid BMC_MOCK_IMAGE" >&2; exit 2 ;; esac
case "$BMC_HARDWARE_PROFILE" in *[!A-Za-z0-9_-]*|'') echo "invalid BMC_HARDWARE_PROFILE" >&2; exit 2 ;; esac
case "$BMC_MACHINE_ROLE" in host|dpu) ;; *) echo "invalid BMC_MACHINE_ROLE" >&2; exit 2 ;; esac
case "$BMC_HPE_ILO5_LEGACY_GRACEFUL_RESTART" in
  true|false) ;;
  *) echo "invalid BMC_HPE_ILO5_LEGACY_GRACEFUL_RESTART" >&2; exit 2 ;;
esac
case "$BMC_CHASSIS_SERIAL" in
  *[!A-Za-z0-9._-]*|-*) echo "invalid BMC_CHASSIS_SERIAL" >&2; exit 2 ;;
esac
for numeric in "$BMC_INSTANCE_INDEX" "$BMC_DPU_COUNT" "$BMC_DPU_INDEX" "$BMC_PORT"; do
  case "$numeric" in *[!0-9]*|'') echo "invalid numeric BMC configuration" >&2; exit 2 ;; esac
done
for firmware in \
  "$BMC_DPU_BMC_FIRMWARE" \
  "$BMC_DPU_UEFI_FIRMWARE" \
  "$BMC_DPU_BSP_FIRMWARE" \
  "$BMC_DPU_CEC_FIRMWARE" \
  "$BMC_DPU_NIC_FIRMWARE"; do
  case "$firmware" in
    *[!A-Za-z0-9_./,:=@-]*|'') echo "invalid DPU firmware configuration" >&2; exit 2 ;;
  esac
done
if ! podman image exists "$BMC_MOCK_IMAGE"; then
  echo "BMC container is missing from this image; rebuild with the required container: $BMC_MOCK_IMAGE" >&2
  exit 1
fi
# Account state belongs to this guest, not the disposable container layer.
install -d -m 0700 /var/lib/vm-bmc-mock
set -- \
  --state-file /var/lib/vm-bmc-mock/accounts.json \
  --port "$BMC_PORT" \
  --machine-role "$BMC_MACHINE_ROLE" \
  --state-backend libvirt \
  --hardware-profile "$BMC_HARDWARE_PROFILE" \
  --dpu-count "$BMC_DPU_COUNT" \
  --instance-index "$BMC_INSTANCE_INDEX" \
  --libvirt-domain power-target \
  --libvirt-uri vm:///system \
  --virsh-path /usr/local/libexec/vm-bmc-virsh
if [ "$BMC_DPU_COUNT" -gt 0 ]; then
  set -- "$@" \
    --dpu-bmc-firmware "$BMC_DPU_BMC_FIRMWARE" \
    --dpu-uefi-firmware "$BMC_DPU_UEFI_FIRMWARE" \
    --dpu-bsp-firmware "$BMC_DPU_BSP_FIRMWARE" \
    --dpu-cec-firmware "$BMC_DPU_CEC_FIRMWARE" \
    --dpu-nic-firmware "$BMC_DPU_NIC_FIRMWARE"
fi
if [ "$BMC_MACHINE_ROLE" = dpu ]; then
  set -- "$@" --dpu-index "$BMC_DPU_INDEX"
fi
if [ -n "$BMC_CHASSIS_SERIAL" ]; then
  set -- "$@" --chassis-serial "$BMC_CHASSIS_SERIAL"
fi
# Opt-in emulation of HPE iLO 5 firmware before 2.90; see bmc-mock/README.md.
if [ "$BMC_HPE_ILO5_LEGACY_GRACEFUL_RESTART" = true ]; then
  set -- "$@" --hpe-ilo5-legacy-graceful-restart
fi

# The image runs the vm-bmc-mock adapter (adapter/): upstream bmc-mock's options
# plus the VM's Redfish media extensions. Name it, so an image built without the
# adapter fails to start instead of serving without those extensions.
# Expose only this BMC's board-control register to its shim.
if [ "$BMC_MACHINE_ROLE" = host ]; then
  board_bar=
  for pci in /sys/bus/pci/devices/*; do
    [ -r "$pci/vendor" ] && [ "$(cat "$pci/vendor")" = 0x1234 ] &&
      [ "$(cat "$pci/device")" = 0x11f2 ] || continue
    [ -z "$board_bar" ] || { echo "ambiguous board-power attachment" >&2; exit 1; }
    board_bar=$(readlink -f "$pci/resource0")
    if [ "$(cat "$pci/enable")" = 0 ]; then echo 1 > "$pci/enable"; fi
  done
fi
# The last board cycle is kept beside the account state, so that a client's
# retry still joins it after this service restarted.
if [ -n "${board_bar:-}" ]; then
  set -- "$@" --board-power --board-cycle-file /var/lib/vm-bmc-mock/board-cycle.json
fi
set -- "$BMC_MOCK_IMAGE" "$@"
if [ -n "${board_bar:-}" ]; then
  set -- --mount "type=bind,src=$board_bar,target=/run/vm-board-power" "$@"
fi
exec podman run --pull=never \
  --rm \
  --replace \
  --name vm-bmc-mock \
  --entrypoint /usr/local/bin/vm-bmc-mock \
  --network host \
  --security-opt seccomp=unconfined \
  --volume /var/lib/vm-bmc-mock:/var/lib/vm-bmc-mock:rw \
  --volume vm-bmc-virsh-media:/var/lib/vm-bmc-virsh:rw \
  --volume /usr/local/libexec/vm-bmc-virsh:/usr/local/libexec/vm-bmc-virsh:ro \
  "$@"
