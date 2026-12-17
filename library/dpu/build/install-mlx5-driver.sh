#!/usr/bin/env bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
set -euo pipefail

# Run only in the image builder. The external, unmodified runtime packages are
# downloaded into the guest; no vendor kernel source is part of this checkout.
# DOCA 3.6.1 probes both xsk_buff_get_metadata signatures used by Noble.
# Its OFED package requires DKMS >= 3.4.3, included in the same repository.
. /etc/os-release
if [[ ${ID:-} != ubuntu || ${VERSION_ID:-} != 24.04 || $(dpkg --print-architecture) != arm64 ]]; then
  echo 'The DPU mlx5 driver requires Ubuntu 24.04 ARM64.' >&2
  exit 1
fi
export DEBIAN_FRONTEND=noninteractive
apt-get update
apt-get install -y --no-install-recommends curl ca-certificates linux-image-generic linux-headers-generic mstflint

# MFT (mft + kernel-mft-dkms) provides the real mlxprivhost, mlxconfig,
# mlxfwreset and flint CLIs, plus the mst_pci/mst_pciconf kernel modules that
# `mst start` needs to create a working /dev/mst/<name> device node.
# DPF's own dpuagent calls mlxprivhost against that node directly to set DPU
# zero-trust mode. Pulled from the same DOCA repo as the MLNX_OFED driver
# below so the MFT userspace tools and kernel module stay version-matched.
driver_dir=$(mktemp -d /var/tmp/vm-dpu-driver.XXXXXX)
trap 'rm -rf -- "$driver_dir"' EXIT
repo=https://linux.mellanox.com/public/repo/doca/3.6.1/ubuntu24.04/arm64-sbsa/pool
while read -r checksum filename; do
  curl --fail --silent --show-error --location --retry 3 "$repo/$filename" -o "$driver_dir/$filename"
  printf '%s  %s\n' "$checksum" "$driver_dir/$filename" | sha256sum --check --status
done <<'PACKAGES'
f579240cbe5e825ed00f7f54c5322b763c7bb8ac8be6a2f96c43193a2dd2fd93 dkms_3.4.3-1_all.deb
70eb35d4572fc8a12de6f14fb027cd9cd7489215a9a9bd0f5a2c70efff57d9e7 kernel-mft-dkms_4.38.1-12_all.deb
d15bf6b32ba78c25556b2d99f9ed4890f8295974882f880cea925ea9bb35578e mft_4.38.1.12-1_arm64.deb
d0567bedd32fa407fab971eb9cfee48a7acaf54f64f1b7a5a18f67c38217bc90 mlnx-iproute2_2610.0.1-1_arm64.deb
d0a559dbf7998758e04197cc34ae3f191d179b941f96393d42d5bfc7f0c2d2dc mlnx-ofed-kernel-dkms_2610.0.77-1_all.deb
b0a7de7630c5334752297c618fb612fecf8e8680b61097d684bfbe14fc05ddb0 mlnx-ofed-kernel-utils_2610.0.77-1_arm64.deb
38312edbf09f71ece44971b3bb5e6fe0dd4feac7fbaa72b01c7dd81922110188 mlnx-tools_2610.0.5-1_arm64.deb
PACKAGES
apt-get install -y --no-install-recommends "$driver_dir/"*.deb

# mlnx-sf and dpu-agent invoke mlxdevm by name from a system service.
# Expose only that vendor CLI without replacing the system iproute2 tools.
ln -sfn /opt/mellanox/iproute2/sbin/mlxdevm /usr/sbin/mlxdevm
mlxdevm -V

# Select the installed GA kernel, not the running builder kernel. Refuse a
# successful build if DKMS left the stock mlx5 module as the selected driver.
kernel=$(find /lib/modules -mindepth 1 -maxdepth 1 -type d -name '6.8.*-generic' -printf '%f\n' | sort -V | tail -n 1)
if [[ -z $kernel ]]; then
  echo 'The DPU image has no installed 6.8 generic kernel.' >&2
  exit 1
fi
dkms autoinstall -k "$kernel"
depmod -a "$kernel"
module=$(modinfo -k "$kernel" -F filename mlx5_core)
case "$module" in
  */updates/dkms/*) ;;
  *) echo "The vendor mlx5 driver was not selected for kernel $kernel: $module" >&2; exit 1 ;;
esac
modinfo -k "$kernel" fwctl >/dev/null
modinfo -k "$kernel" mst_pci >/dev/null
modinfo -k "$kernel" mst_pciconf >/dev/null
install -d -m 0755 /etc/modprobe.d /etc/default/grub.d
# openibd explicitly loads mlx5_ib, bypassing a module blacklist. Keep its
# mlx5 loader disabled and let modules-load/udev load the Ethernet driver.
sed -i '/^[[:space:]]*MLX5_LOAD=/d' /etc/infiniband/openib.conf
printf '%s\n' 'MLX5_LOAD=no' >>/etc/infiniband/openib.conf
printf '%s\n' 'blacklist mlx5_ib' 'install mlx5_ib /bin/false' >/etc/modprobe.d/mlx5-ethernet-only.conf
# Match the kernel checked above even if the base image contains another ABI.
printf 'GRUB_DEFAULT="Advanced options for Ubuntu>Ubuntu, with Linux %s"\n' "$kernel" >/etc/default/grub.d/60-vm-dpu-kernel.cfg
update-initramfs -u -k "$kernel"
update-grub
install -d -m 0755 /usr/share/vm
driver=$(dpkg-query -W -f='${Version}' mlnx-ofed-kernel-dkms)
printf '%s\n' "kernel=$kernel" "driver=$driver" > /usr/share/vm/dpu-driver
