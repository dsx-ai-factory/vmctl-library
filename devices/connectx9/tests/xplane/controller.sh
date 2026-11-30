#!/bin/bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT

set -euo pipefail
mkdir -p /var/run/xplane
ovs-vsctl add-br br-xplane
ovs-vsctl set Bridge br-xplane fail_mode=secure
ovs-vsctl add-br br-host
for pair in ens18np0:0 ens19np1:1; do
 iface=${pair%:*}; plane=${pair#*:}
 ip link set "$iface" mtu 4096 up
 ovs-vsctl add-port br-xplane "$iface"
 ovs-vsctl set Interface "$iface" external_ids:xplane=true external_ids:xplane-group-id=cx9 external_ids:xplane-uplink=true external_ids:xplane-plane-id="$plane"
done
ovs-vsctl add-port br-xplane xp-down -- set Interface xp-down type=patch options:peer=host-up external_ids:xplane=true external_ids:xplane-group-id=cx9 external_ids:xplane-downlink=patch
ovs-vsctl add-port br-host host-up -- set Interface host-up type=patch options:peer=xp-down
ovs-vsctl add-port br-host ens18nc1pf0
ip link set ens18nc1pf0 mtu 4096 up
cat > /tmp/xplane.toml <<'TOML'
[capabilities]
spcx = true
remote_failures = true
mp_pipeline_init = true
[logging]
level = "debug"
TOML
systemd-run --unit=cx9-xplane /tmp/xplane --config /tmp/xplane.toml
