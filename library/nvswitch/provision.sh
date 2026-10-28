#!/usr/bin/env bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0

set -euo pipefail

export DEBIAN_FRONTEND=noninteractive
# Ubuntu's unattended-upgrades may hold the dpkg lock right after boot;
# wait for it instead of failing the build.
apt_get() {
  apt-get -o DPkg::Lock::Timeout=600 "$@"
}
source_dir=/tmp/nvswitch-source
output_dir=/tmp/nvos-sim-out

cloud-init status --wait
apt_get update
apt_get install -y --no-install-recommends ca-certificates curl patch podman

sh "$source_dir/build-nvos-sim.sh" "$output_dir"

install -D -m 0755 "$output_dir/nvos-sim" /usr/local/libexec/nvos-sim
# One binary serves the daemon, the nv command and the SSH login.
ln -sf /usr/local/libexec/nvos-sim /usr/local/bin/nv
ln -sf /usr/local/libexec/nvos-sim /usr/local/bin/nmxc
ln -sf /usr/local/libexec/nvos-sim /usr/local/libexec/nvos-login

# The NVOS administrator. nvos-sim keeps its system password equal to the
# NVOS one; until it first runs the account cannot log in. Ubuntu already has
# the administrators group "admin", which becomes the account's group.
useradd --create-home --shell /bin/bash --gid admin admin
passwd --lock admin
install -d -o admin -g admin -m 0755 /host /host/nos-images
install -m 0644 "$source_dir/sshd-nvos.conf" /etc/ssh/sshd_config.d/10-nvos.conf
sshd -t
install -d -m 0755 /etc/vm
install -m 0644 "$source_dir/defaults.env" /etc/vm/nvswitch-defaults
install -m 0644 "$source_dir/nvos-sim.service" /etc/systemd/system/nvos-sim.service
install -m 0755 "$source_dir/first-boot.sh" /usr/local/libexec/vm-first-boot
install -m 0755 "$source_dir/configure-management.sh" /usr/local/libexec/nvos-configure-management

# The toolchain container was only needed to compile; the tray runs the binary.
podman system reset --force
apt_get purge -y --auto-remove podman
apt_get clean
rm -rf "$source_dir" "$output_dir"

# Child builds and final VMs must see their own NoCloud instance identity.
cloud-init clean --logs
rm -f /var/lib/dbus/machine-id
truncate -s 0 /etc/machine-id
