#!/usr/bin/env bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0
#
# Installs the guest side of the simulated GB200 GPUs into this running Ubuntu
# system, as an OS image would carry it:
#
#   the stub nvidia driver      built for every installed kernel, in updates/
#   the NVML stack              Mokka's mock NVML and NVIDIA's nvidia-smi
#   nvidia-gpu-tray             the tray tool, built from DEVICE/tool
#   the profile hook            its udev rule and boot unit
#
# The mock NVML reads /etc/nvml-mock, which links to the profile and fabric
# overrides the hook writes under /run. Run as root from a copy of the device
# directory; it fetches pinned sources. The build packages it adds, and its
# build caches, are removed again, so an image stays the size it was.
#
#   install.sh DEVICE
set -euo pipefail

device=$(cd -- "${1:?usage: install.sh DEVICE}" && pwd)

export DEBIAN_FRONTEND=noninteractive GOTOOLCHAIN=auto
kernels=$(find /lib/modules -mindepth 1 -maxdepth 1 -printf '%f\n' | sort)
build_packages=(build-essential ca-certificates curl dpkg-dev golang-go patch)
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

bash "$device/guest/mokka/build.sh" /
ldconfig
(cd "$device/tool" && go build -buildvcs=false -o /usr/local/bin/nvidia-gpu-tray .)

install -m 0755 "$device/guest/systemd/vmctl-nvidia-gpu-profile" \
  /usr/local/libexec/vmctl-nvidia-gpu-profile
install -m 0644 "$device/guest/systemd/vmctl-nvidia-gpu-profile.service" \
  /etc/systemd/system/vmctl-nvidia-gpu-profile.service
install -m 0644 "$device/guest/udev/70-vmctl-nvidia-gpu.rules" \
  /usr/lib/udev/rules.d/70-vmctl-nvidia-gpu.rules
install -d -m 0755 /etc/nvml-mock
ln -sfn /run/nvml-mock/config.yaml /etc/nvml-mock/config.yaml
ln -sfn /run/nvml-mock/overrides.yaml /etc/nvml-mock/overrides.yaml
systemctl daemon-reload
systemctl enable vmctl-nvidia-gpu-profile.service
# A running udev reads the new rule before the driver next binds.
if [ -d /run/udev ]; then
  udevadm control --reload
fi

if ((${#added[@]})); then
  apt-mark auto "${added[@]}" >/dev/null
  apt-get -o DPkg::Lock::Timeout=600 autoremove -y -qq --purge >/dev/null
fi
apt-get clean
rm -rf -- "${GOPATH:-$HOME/go}" "${GOCACHE:-$HOME/.cache/go-build}"
