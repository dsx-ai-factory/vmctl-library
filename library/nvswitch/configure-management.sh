#!/bin/sh
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0
#
# Configures the NVOS management port from the deployment environment.
#
#   NVOS_MGMT_MAC      MAC of the management NIC. When unset, the image's
#                      default network configuration is kept.
#   NVOS_MGMT_ADDRESS  Static address in CIDR form; DHCP when unset, as from
#                      the site's DHCP server.
#   NVOS_MGMT_GATEWAY  Optional default gateway for a static address.
#
# With a management NIC selected, NVOS owns the network configuration: the
# NVLink port NICs stay unmanaged, for nvos-sim to configure.
set -eu

netplan_dir=${NVOS_NETPLAN_DIR:-/etc/netplan}
netplan=${NVOS_NETPLAN_COMMAND:-netplan}
parent_config=$netplan_dir/50-vm-library.yaml
config=$netplan_dir/60-nvos-management.yaml
mac=${NVOS_MGMT_MAC:-}
address=${NVOS_MGMT_ADDRESS:-}
gateway=${NVOS_MGMT_GATEWAY:-}

fail() {
  printf 'nvos management configuration is invalid\n  %s\n' "$1" >&2
  exit 1
}

if [ -z "$mac" ]; then
  if [ -n "$address$gateway" ]; then
    fail "NVOS_MGMT_ADDRESS and NVOS_MGMT_GATEWAY require NVOS_MGMT_MAC"
  fi
  exit 0
fi
printf '%s\n' "$mac" | grep -Eqx '([0-9A-Fa-f]{2}:){5}[0-9A-Fa-f]{2}' \
  || fail "management mac: $mac"
mac=$(printf '%s' "$mac" | tr 'A-F' 'a-f')
if [ -n "$address" ]; then
  printf '%s\n' "$address" | grep -Eqx '[0-9]{1,3}(\.[0-9]{1,3}){3}/[0-9]{1,2}' \
    || fail "management address: $address (expected IPv4 CIDR)"
fi
if [ -n "$gateway" ]; then
  [ -n "$address" ] || fail "NVOS_MGMT_GATEWAY requires NVOS_MGMT_ADDRESS"
  printf '%s\n' "$gateway" | grep -Eqx '[0-9]{1,3}(\.[0-9]{1,3}){3}' \
    || fail "management gateway: $gateway"
fi

# netplan configuration must be private, but the networkd files that
# netplan generates from it must stay readable to systemd-networkd.
(
umask 077
{
  printf 'network:\n  version: 2\n  ethernets:\n    mgmt:\n'
  printf '      match:\n        macaddress: "%s"\n' "$mac"
  if [ -n "$address" ]; then
    printf '      dhcp4: false\n      addresses: ["%s"]\n' "$address"
    if [ -n "$gateway" ]; then
      printf '      routes:\n        - to: default\n          via: "%s"\n' "$gateway"
    fi
  else
    printf '      dhcp4: true\n'
  fi
} >"$config.tmp"
mv "$config.tmp" "$config"
)
rm -f "$parent_config"
$netplan apply
