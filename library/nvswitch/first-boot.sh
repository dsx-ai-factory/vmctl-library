#!/bin/sh
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0
#
# The guest environment hook runs at a deployment's first boot, after
# /etc/vm/environment is written. NVOS is enabled here rather than in the
# image, so its first start already sees the deployment's identity and
# inventory; every later boot, such as a BMC power cycle, starts it again.
set -eu
if [ -x /usr/local/libexec/vm-library-authorize-key ]; then
  /usr/local/libexec/vm-library-authorize-key
fi
set -a
. /etc/vm/nvswitch-defaults
if [ -r /etc/vm/environment ]; then
  . /etc/vm/environment
fi
set +a
/usr/local/libexec/nvos-configure-management
systemctl enable --now nvos-sim.service
