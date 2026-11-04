#!/bin/bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
set -euo pipefail
here=$(cd -- "$(dirname -- "$0")" && pwd)
export NEEDRESTART_MODE=l
bash "$here/install-mlx5-driver.sh"
bash "$here/install-doca-openvswitch.sh"
bash "$here/install-doca-sdk.sh"
install -d /etc/systemd/system/ovs-vswitchd.service.d /usr/local/lib/vmctl
install -m 0644 "$here/20-nico-doca.conf" /etc/systemd/system/ovs-vswitchd.service.d/20-doca.conf
systemctl disable openvswitch-switch.service ovs-vswitchd.service
systemctl mask systemd-networkd-wait-online.service
apt-get update
apt-get install -y --no-install-recommends python3 ethtool tcpdump iputils-ping
install -m 0644 "$here/mlx5_lab.py" /usr/local/lib/vmctl/mlx5_lab.py
install -m 0755 "$here/mlx5-ovs.py" /usr/local/sbin/mlx5-ovs
install -m 0755 "$here/mlx5-flow-prepare.py" /usr/local/sbin/mlx5-flow-prepare
# SDK package profile files supply its DPDK pkg-config and library paths.
bash -lc 'source /etc/profile.d/doca-runtime.sh
set -e
meson setup /tmp/build-qualification /tmp/mlx5-build/qualification
ninja -C /tmp/build-qualification install
meson setup /tmp/build-vendor-switch /opt/mellanox/doca/samples/doca_flow/flow_switch_single
ninja -C /tmp/build-vendor-switch
install -m755 /tmp/build-vendor-switch/doca_flow_switch_single /usr/local/bin/doca_flow_switch_single'
printf '%s\n' 'DOCA SDK 3.4.0112; DOCA OVS 3.4.0040; mlx5 qualification v1' >/usr/share/vm/mlx5-doca-runtime
apt-get clean
rm -rf /tmp/build-qualification /tmp/build-vendor-switch /tmp/mlx5-build /var/lib/apt/lists/*
