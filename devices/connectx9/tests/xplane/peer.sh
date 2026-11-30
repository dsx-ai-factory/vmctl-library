#!/bin/bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT

set -euo pipefail
for pair in ens18np0:0 ens19np0:1; do
 iface=${pair%:*}; plane=${pair#*:}
 ip netns add plane$plane
 ip link set "$iface" down
 ip link set "$iface" netns plane$plane
 ip -n plane$plane link set lo up
 ip -n plane$plane link set "$iface" mtu 4096 up
 ip -n plane$plane address add 198.18.50.2/24 dev "$iface"
done
