#!/usr/bin/env bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
#
# Boots an ARM64 Ubuntu VM with one simulated GB200 tray (four GPU functions),
# builds the guest stub driver in it and checks that Scout's GPU gate, a
# libudev match on vendor=0x10de and driver=nvidia, finds no GPUs before the
# driver loads and all four after. Then fails one GPU and clears the fault
# from the host (FAULT.md) and checks that the guest follows both changes
# without restarting: each must bring a change uevent for that GPU's PCI
# device and the matching health, and leave the other GPUs alone. Owns the
# stack and removes it, including after failure.
#
# The fault markers are written into the tray's device storage in the vm
# state directory; set VM_STATE_DIR when the stack is not in the default one.
# The test writes them directly, as `nvidia-gpu-tray fault` does, because it
# needs only vm on the host and the tray tool would need a Go toolchain.
set -euo pipefail
fixture=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
device=$(cd -- "$fixture/../.." && pwd)
machine=nvidia-gpu-udev

cleanup() {
    status=$?
    trap - EXIT
    if [[ -n ${marker-} ]]; then
        rm -f -- "$marker"
    fi
    if [[ -n ${monitoring-} ]]; then
        vm shell "$machine" -- sudo bash /tmp/nvidia-gpu/fault-guest.sh stop >/dev/null 2>&1 || true
    fi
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
tar -C "$device" -c guest/kmod -C "$fixture" scout-gpu-gate.c fault-guest.sh uevents.sh |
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

# Fault injection: GPU 1 fails and recovers while the guest keeps running.
state=${VM_STATE_DIR:-${XDG_CONFIG_HOME:-$HOME/.config}/vm}
tray=$(vm device inspect --format json "$machine/tray" | sed -n 's/^  "id": "\(.*\)",\{0,1\}$/\1/p' | head -n 1)
marker=$state/devices/$tray/files/fault-gpu1
if [[ -z $tray || ! -d ${marker%/*} ]]; then
    printf 'Could not find the tray device storage: %s\n' "${marker%/*}" >&2
    exit 1
fi

# The guest half (fault-guest.sh) finds GPU 1's PCI device from the stub's
# gpu_index, records kernel uevents and checks each phase: a change uevent for
# that device newer than the previous phase's, the wanted health, and the
# other GPUs ok and without any change uevent. It prints the number of change
# uevents seen for GPU 1, which the next phase must exceed.
guest_fault() {
    local seen
    seen=$(vm shell "$machine" -- sudo bash /tmp/nvidia-gpu/fault-guest.sh "$@" | tail -n 1)
    if [[ ! $seen =~ ^[0-9]+$ ]]; then
        printf 'fault-guest.sh %s did not print a uevent count: %s\n' "$*" "$seen" >&2
        return 1
    fi
    printf '%s\n' "$seen"
}

monitoring=1
seen=$(guest_fault start 1)
: >"$marker"
seen=$(guest_fault expect fault-set failed "$seen")
rm -- "$marker"
seen=$(guest_fault expect fault-cleared ok "$seen")
vm shell "$machine" -- sudo bash /tmp/nvidia-gpu/fault-guest.sh stop
monitoring=
echo "Fault injection: GPU 1 failed and recovered, with a change uevent for each ($seen in all)"
