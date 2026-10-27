#!/usr/bin/env bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0
#
# Boots the udev fixture's VM (one simulated GB200 tray), builds the stub
# driver, installs the guest NVML stack (guest/mokka/build.sh), the tray tool
# and its udev rule, then loads the driver. The rule must write the mock NVML
# profile as the GPUs bind, before udev settles. It then runs NICo Scout's exact
# nvidia-smi query against NVIDIA's unmodified nvidia-smi. Checks that every
# row parses as Scout parses it, that each GPU's fabric GUID is its PDI, and
# that the GPUs match the switch inventory the tool derives from the tray's
# parameters. Owns the stack and removes it, including after failure.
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
tar -C "$device" -c --exclude tool/testdata guest model tool go.mod -C "$fixture" check-scout-query.py |
    vm shell "$machine" -- bash -c 'rm -rf /tmp/nvidia-gpu && mkdir /tmp/nvidia-gpu && tar -C /tmp/nvidia-gpu -x'
vm shell "$machine" -- sudo bash -se <<'GUEST'
set -euo pipefail
cd /tmp/nvidia-gpu
export DEBIAN_FRONTEND=noninteractive GOTOOLCHAIN=auto
apt-get -o DPkg::Lock::Timeout=600 update -qq
apt-get -o DPkg::Lock::Timeout=600 install -y -qq \
    build-essential golang-go patch curl "linux-headers-$(uname -r)" >/dev/null
make -C guest/kmod >/dev/null

# Install the guest stack as an image would, then load the driver: the udev
# rule must write the profile as the GPUs bind, with no other step.
bash guest/mokka/build.sh /
ldconfig
(cd tool && go build -buildvcs=false -o /usr/local/bin/nvidia-gpu-tray .)
install -m 0755 guest/systemd/vmctl-nvidia-gpu-profile /usr/local/libexec/vmctl-nvidia-gpu-profile
install -m 0644 guest/udev/70-vmctl-nvidia-gpu.rules /etc/udev/rules.d/70-vmctl-nvidia-gpu.rules
install -d /etc/nvml-mock
ln -sfn /run/nvml-mock/config.yaml /etc/nvml-mock/config.yaml
udevadm control --reload
insmod guest/kmod/nvidia.ko
udevadm settle
test -s /run/nvml-mock/config.yaml || {
    echo 'the udev rule did not write the mock NVML profile when the GPUs bound' >&2
    exit 1
}
# The switch-side inventory for the fixture's tray parameters.
nvidia-gpu-tray inventory --chassis-serial 1822725100777 --slot-number 22 \
    --tray-index 12 --host-id 2 >inventory.json

# Scout's invocation, verbatim (crates/host-support/src/hardware_enumeration/gpu.rs
# at infra-controller 5bd234db).
timeout --kill-after=120s 60s nvidia-smi --format=csv,noheader \
    --query-gpu=name,serial,driver_version,vbios_version,inforom.image,memory.total,clocks.applications.gr,pci.bus_id,platform.chassis_serial_number,platform.slot_number,platform.tray_index,platform.host_id,platform.module_id,platform.gpu_fabric_guid \
    | tee scout.csv
nvidia-smi --format=csv,noheader --query-gpu=uuid,pci.bus_id,platform.gpu_fabric_guid >identity.csv
python3 check-scout-query.py scout.csv identity.csv inventory.json
GUEST
