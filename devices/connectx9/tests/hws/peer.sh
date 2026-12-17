#!/usr/bin/env bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
set -euo pipefail
export DEBIAN_FRONTEND=noninteractive
apt-get update -qq
apt-get install -y "linux-modules-extra-$(uname -r)"
modprobe mlx5_ib
[[ $(cat /sys/class/net/ens18np0/address) == 02:00:00:09:70:02 ]]
ip address replace 198.18.70.2/24 dev ens18np0
ip link set ens18np0 up
