#!/bin/bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
set -euo pipefail
here=$(cd -- "$(dirname -- "$0")" && pwd)
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
repository=https://linux.mellanox.com/public/repo/doca/3.4.0/ubuntu24.04/arm64-sbsa/pool
while read -r checksum filename; do
    curl --fail --silent --show-error --location --max-time 300 --retry 4 --retry-all-errors "$repository/$filename" -o "$work/$filename"
    printf '%s  %s\n' "$checksum" "$work/$filename" | sha256sum -c -
done < "$here/sdk-packages.sha256"
export DEBIAN_FRONTEND=noninteractive NEEDRESTART_MODE=l
apt-get update
apt-get -o DPkg::Lock::Timeout=900 -o Dpkg::Options::=--force-confold install -y --no-install-recommends "$work"/*.deb meson ninja-build pkg-config build-essential libjson-c-dev
