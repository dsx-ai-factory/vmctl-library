#!/usr/bin/env bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0
#
# Boots the udev fixture's VM (one simulated GB200 tray), loads the stub
# driver, builds the guest NVML stack (guest/mokka/build.sh) and runs NICo
# Scout's exact nvidia-smi query against NVIDIA's unmodified nvidia-smi. Checks
# that every row parses as Scout parses it and that each GPU's fabric GUID is
# its PDI. Owns the stack and removes it, including after failure.
set -euo pipefail
fixture=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
device=$(cd -- "$fixture/../.." && pwd)
stack=$device/tests/udev/vm.yaml
machine=nvidia-gpu-udev

cleanup() {
    status=$?
    trap - EXIT
    if (( status != 0 )); then
        vm shell "$machine" -- sudo dmesg 2>&1 | tail -n 30 >&2 || true
    fi
    if ! vm stack down -f "$stack" --force >/dev/null 2>&1; then
        echo "Could not remove the nvidia-gpu-udev stack." >&2
        status=1
    fi
    exit "$status"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

vm stack up -f "$stack"
tar -C "$device" -c guest -C "$fixture" check-scout-query.py |
    vm shell "$machine" -- bash -c 'rm -rf /tmp/nvidia-gpu && mkdir /tmp/nvidia-gpu && tar -C /tmp/nvidia-gpu -x'
vm shell "$machine" -- sudo bash -se <<'GUEST'
set -euo pipefail
cd /tmp/nvidia-gpu
export DEBIAN_FRONTEND=noninteractive GOTOOLCHAIN=auto
apt-get -o DPkg::Lock::Timeout=600 update -qq
apt-get -o DPkg::Lock::Timeout=600 install -y -qq \
    build-essential golang-go patch curl "linux-headers-$(uname -r)" >/dev/null
make -C guest/kmod >/dev/null
insmod guest/kmod/nvidia.ko
udevadm settle

bash guest/mokka/build.sh /
ldconfig
# Mokka's GB200 profile, with the bus IDs of this VM's four GPU functions.
install -d /etc/nvml-mock
sed -e 's/0000:0A:00.0/00000000:01:00.0/' -e 's/0000:0B:00.0/00000000:02:00.0/' \
    -e 's/0000:4A:00.0/00000000:03:00.0/' -e 's/0000:4B:00.0/00000000:04:00.0/' \
    /usr/share/nvml-mock/profiles/gb200.yaml >/etc/nvml-mock/config.yaml

# Scout's invocation, verbatim (crates/host-support/src/hardware_enumeration/gpu.rs
# at infra-controller 5bd234db).
timeout --kill-after=120s 60s nvidia-smi --format=csv,noheader \
    --query-gpu=name,serial,driver_version,vbios_version,inforom.image,memory.total,clocks.applications.gr,pci.bus_id,platform.chassis_serial_number,platform.slot_number,platform.tray_index,platform.host_id,platform.module_id,platform.gpu_fabric_guid \
    | tee scout.csv
nvidia-smi --format=csv,noheader --query-gpu=uuid,pci.bus_id,platform.gpu_fabric_guid >identity.csv
python3 check-scout-query.py scout.csv identity.csv 4
GUEST
