#!/bin/bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
set -euo pipefail
here=$(cd -- "$(dirname -- "$0")" && pwd)
install -m 0644 "$here/mlx5_lab.py" "$here/mlx5_software.py" /usr/local/lib/vmctl/
install -m 0755 "$here/mlx5-flow-prepare.py" /usr/local/sbin/mlx5-flow-prepare
bash -lc 'set -e; meson setup /tmp/build-benchmark /tmp/mlx5-benchmark/qualification; ninja -C /tmp/build-benchmark install'
rm -rf /tmp/build-benchmark /tmp/mlx5-benchmark
