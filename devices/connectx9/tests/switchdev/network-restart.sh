#!/bin/bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
set -euo pipefail
systemctl restart systemd-networkd
for attempt in {1..20}; do
 if ip -4 address show dev ens18np0 | grep -Fq "inet $CX9_TEST_IP/24"; then
  ip -4 address show dev ens18np0
  exit 0
 fi
 sleep 1
done
echo 'Test address did not survive networkd restart' >&2
exit 1
