#!/usr/bin/env bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0
#
# Boots an ARM64 Ubuntu VM with one simulated GB200 tray (four GPU functions),
# builds the guest stub driver in it and checks that Scout's GPU gate, a
# libudev match on vendor=0x10de and driver=nvidia, finds no GPUs before the
# driver loads and all four after. Owns the stack and removes it, including
# after failure.
set -euo pipefail
fixture=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
device=$(cd -- "$fixture/../.." && pwd)
machine=nvidia-gpu-udev

cleanup() {
    status=$?
    trap - EXIT
    if (( status != 0 )); then
        vm shell "$machine" -- sudo dmesg 2>&1 | tail -n 50 >&2 || true
    fi
    if ! vm stack down -f "$fixture/vm.yaml" --force >/dev/null 2>&1; then
        echo "Could not remove the nvidia-gpu-udev stack." >&2
        status=1
    fi
    exit "$status"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

vm stack up -f "$fixture/vm.yaml"
tar -C "$device" -c guest/kmod -C "$fixture" scout-gpu-gate.c |
    vm shell "$machine" -- bash -c 'rm -rf /tmp/nvidia-gpu && mkdir /tmp/nvidia-gpu && tar -C /tmp/nvidia-gpu -x'
vm shell "$machine" -- sudo bash -se <<'GUEST'
set -euo pipefail
cd /tmp/nvidia-gpu
export DEBIAN_FRONTEND=noninteractive
apt-get -o DPkg::Lock::Timeout=600 update -qq
apt-get -o DPkg::Lock::Timeout=600 install -y -qq \
    build-essential libudev-dev pciutils "linux-headers-$(uname -r)" >/dev/null
gcc -Wall -Werror -o scout-gpu-gate scout-gpu-gate.c -ludev
make -C guest/kmod >/dev/null

gpus=$(lspci -n -d 10de:2941 | wc -l)
if [[ $gpus != 4 ]]; then
    printf 'expected 4 GB200 functions (10de:2941), found %s\n' "$gpus" >&2
    lspci -nn >&2
    exit 1
fi
before=$(./scout-gpu-gate | tail -n 1)
if [[ $before != "count 0" ]]; then
    printf 'Scout GPU gate matched before the driver loaded: %s\n' "$before" >&2
    exit 1
fi

insmod guest/kmod/nvidia.ko
udevadm settle
./scout-gpu-gate
after=$(./scout-gpu-gate | tail -n 1)
if [[ $after != "count 4" ]]; then
    printf 'Scout GPU gate after loading the driver: %s, expected count 4\n' "$after" >&2
    exit 1
fi
indexes=$(cat /sys/bus/pci/drivers/nvidia/*/gpu_index | sort | tr '\n' ' ')
if [[ $indexes != "0 1 2 3 " ]]; then
    printf 'GPU indexes: %s, expected 0 1 2 3\n' "$indexes" >&2
    exit 1
fi
echo "Scout GPU gate: 4 GPUs bound to nvidia, indexes $indexes"
GUEST
