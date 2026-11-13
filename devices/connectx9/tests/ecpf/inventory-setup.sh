#!/bin/bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
# SPDX-License-Identifier: Apache-2.0
set -euo pipefail
export DEBIAN_FRONTEND=noninteractive
apt-get update -qq
apt-get install -y libibverbs-dev ibverbs-utils rdma-core build-essential "linux-modules-extra-$(uname -r)"
modprobe mlx5_ib
