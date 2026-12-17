#!/bin/bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
set -euo pipefail
export DEBIAN_FRONTEND=noninteractive
apt-get update -qq
apt-get install -y perftest rdma-core ibverbs-utils "linux-modules-extra-$(uname -r)"
modprobe mlx5_ib
set -- /sys/bus/pci/devices/0000:01:00.0/net/*
[[ $# == 1 && -e $1 ]]
iface=${1##*/}
case $(cat /sys/bus/pci/devices/0000:01:00.0/device) in 0x1025) ;; *) exit 1;; esac
# Package-triggered networkd restarts must retain the test address. A manual
# ip-address assignment alone disappears when networkd reapplies its policy.
cat > /etc/systemd/network/00-cx9-test.network <<NETWORK
[Match]
Name=$iface
[Link]
MTUBytes=4096
[Network]
Address=$CX9_TEST_IP/24
LinkLocalAddressing=no
NETWORK
networkctl reload
networkctl reconfigure "$iface"
ip link set "$iface" mtu 4096 up
ip address replace "$CX9_TEST_IP/24" dev "$iface"
uname -r
ibv_devinfo
