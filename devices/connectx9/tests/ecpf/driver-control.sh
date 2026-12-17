#!/bin/bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
set -euo pipefail
pci=0000:01:00.0
[[ $(cat /sys/bus/pci/devices/$pci/device) == 0x1025 ]]
case "${1:?bind or unbind}" in
 unbind) printf '%s' "$pci" > /sys/bus/pci/drivers/mlx5_core/unbind ;;
 bind) printf '%s' "$pci" > /sys/bus/pci/drivers/mlx5_core/bind ;;
 *) exit 2 ;;
esac
