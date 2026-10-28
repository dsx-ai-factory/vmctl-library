#!/usr/bin/env bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0
#
# Installs the guest side of the simulated GB200 GPUs into this running Ubuntu
# system, as an OS image would carry it:
#
#   the stub nvidia driver      through DKMS, for every installed kernel
#   the NVML stack              Mokka's mock NVML and NVIDIA's nvidia-smi
#   nvidia-gpu-tray             the tray tool, built from DEVICE/tool
#   the profile hook            its udev rule and boot unit
#
# The mock NVML reads /etc/nvml-mock, which links to the profile and fabric
# overrides the hook writes under /run. Run as root from a copy of the device
# directory; it installs build packages and fetches pinned sources.
#
#   install.sh DEVICE
set -euo pipefail

device=$(cd -- "${1:?usage: install.sh DEVICE}" && pwd)
version=$(sed -n 's/^PACKAGE_VERSION="\(.*\)"$/\1/p' "$device/guest/kmod/dkms.conf")
[[ -n $version ]] || {
  printf 'cannot read the driver version\n  expected file: %s\n' "$device/guest/kmod/dkms.conf" >&2
  exit 1
}

export DEBIAN_FRONTEND=noninteractive GOTOOLCHAIN=auto
apt-get -o DPkg::Lock::Timeout=600 update -qq
# shellcheck disable=SC2046 # one headers package per installed kernel
apt-get -o DPkg::Lock::Timeout=600 install -y -qq --no-install-recommends \
  build-essential ca-certificates curl dkms dpkg-dev golang-go patch \
  $(find /lib/modules -mindepth 1 -maxdepth 1 -printf 'linux-headers-%f\n') >/dev/null

source=/usr/src/vmctl-nvidia-gpu-$version
rm -rf -- "$source"
install -d -m 0755 "$source"
install -m 0644 "$device/guest/kmod/nvidia.c" "$device/guest/kmod/Makefile" \
  "$device/guest/kmod/dkms.conf" "$source/"
if dkms status "vmctl-nvidia-gpu/$version" | grep -q .; then
  dkms remove "vmctl-nvidia-gpu/$version" --all
fi
dkms add "vmctl-nvidia-gpu/$version"
for kernel in /lib/modules/*; do
  dkms install "vmctl-nvidia-gpu/$version" -k "${kernel##*/}"
done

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
