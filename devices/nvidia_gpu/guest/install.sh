#!/usr/bin/env bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
#
# Installs the guest side of the simulated GB200 GPUs into this running Ubuntu
# system, as an OS image would carry it:
#
#   the stub nvidia driver      built for every installed kernel, in updates/
#
# Run as root from a copy of the device directory. Packages installed only
# for compilation are removed afterwards.
#
#   install.sh DEVICE
set -euo pipefail

device=$(cd -- "${1:?usage: install.sh DEVICE}" && pwd)

export DEBIAN_FRONTEND=noninteractive
kernels=$(find /lib/modules -mindepth 1 -maxdepth 1 -printf '%f\n' | sort)
build_packages=(build-essential)
while read -r kernel; do
  build_packages+=("linux-headers-$kernel")
done <<<"$kernels"
# Only packages this script adds are removed afterwards.
added=()
for package in "${build_packages[@]}"; do
  if ! dpkg-query -W -f='${Status}' "$package" 2>/dev/null | grep -q 'install ok installed'; then
    added+=("$package")
  fi
done
apt-get -o DPkg::Lock::Timeout=600 update -qq
apt-get -o DPkg::Lock::Timeout=600 install -y -qq --no-install-recommends \
  "${build_packages[@]}" >/dev/null

work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
while read -r kernel; do
  cp -R "$device/guest/kmod" "$work/kmod-$kernel"
  make -C "$work/kmod-$kernel" KERNELRELEASE="$kernel" >/dev/null
  install -D -m 0644 "$work/kmod-$kernel/nvidia.ko" \
    "/lib/modules/$kernel/updates/vmctl-nvidia-gpu/nvidia.ko"
  depmod "$kernel"
done <<<"$kernels"

if ((${#added[@]})); then
  apt-mark auto "${added[@]}" >/dev/null
  apt-get -o DPkg::Lock::Timeout=600 autoremove -y -qq --purge >/dev/null
fi
apt-get clean
