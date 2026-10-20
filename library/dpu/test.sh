#!/usr/bin/env bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0
set -euo pipefail
directory=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
export PYTHONDONTWRITEBYTECODE=1
python3 "$directory/tests/build-context/test.py"
python3 "$directory/tests/disable-gro/test.py"
for test in "$directory"/tests/native-runtime/test-*.py; do
  python3 "$test"
done
for name in bootstrap-cni containerd-durability lldp-mountpoint apt-lock   dpu-host-port rdma-namespace hbn-apparmor kubelet-node-ip scout-lifecycle; do
  bash "$directory/tests/$name/test.sh"
done
