#!/bin/sh
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0
#
# The guest environment hook runs at every deployment boot, after
# /etc/vm/environment is written. NVOS starts here rather than as an enabled
# unit, so it always sees the deployment's identity and inventory.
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
systemctl start nvos-sim.service
