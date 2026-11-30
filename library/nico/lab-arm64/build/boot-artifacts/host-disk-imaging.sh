#!/bin/bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT

set -euo pipefail

if [ -w /dev/console ]; then
  exec >/dev/console 2>&1
fi

exec /opt/forge/nico-local-host-firmware-installer
