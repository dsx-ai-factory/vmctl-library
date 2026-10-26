#!/bin/sh
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0
#
# Gives the harness its address on the switch management network:
# RMS_MGMT_MAC selects the NIC and RMS_MGMT_ADDRESS is its CIDR address.
set -eu
if [ -x /usr/local/libexec/vm-library-authorize-key ]; then
  /usr/local/libexec/vm-library-authorize-key
fi
. /etc/vm/environment
: "${RMS_MGMT_MAC:?RMS_MGMT_MAC is required}"
: "${RMS_MGMT_ADDRESS:?RMS_MGMT_ADDRESS is required}"
(
umask 077
printf 'network:\n  version: 2\n  ethernets:\n    mgmt:\n      match:\n        macaddress: "%s"\n      dhcp4: false\n      addresses: ["%s"]\n' \
  "$RMS_MGMT_MAC" "$RMS_MGMT_ADDRESS" >/etc/netplan/60-rms-management.yaml
)
rm -f /etc/netplan/50-vm-library.yaml
netplan apply
