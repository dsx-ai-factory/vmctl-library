#!/bin/bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
set -euo pipefail
export DEBIAN_FRONTEND=noninteractive
apt-get update -qq
apt-get install -y libibverbs-dev ibverbs-utils rdma-core build-essential "linux-modules-extra-$(uname -r)"
modprobe mlx5_ib
