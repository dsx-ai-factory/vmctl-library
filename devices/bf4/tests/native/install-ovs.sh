#!/usr/bin/env bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
set -eu
export DEBIAN_FRONTEND=noninteractive
python3 - <<'PY'
import urllib.request,pathlib
base='https://linux.mellanox.com/public/repo/doca/3.5.0/ubuntu24.04/arm64-dpu'
data=urllib.request.urlopen(base+'/nvidia-doca-debian-gpg-public-key.asc',timeout=30).read()
p=pathlib.Path('/usr/share/keyrings/astra-doca.'+('asc' if data.startswith(b'-----BEGIN') else 'gpg'));p.write_bytes(data)
pathlib.Path('/etc/apt/sources.list.d/astra-doca.sources').write_text('Types: deb\nURIs: '+base+'\nSuites: /\nSigned-By: '+str(p)+'\n')
PY
apt-get update -qq
# Newer Ubuntu kernels ship mlx5 in the main modules package.
if ! modinfo mlx5_ib >/dev/null 2>&1; then
 apt-get install -y "linux-modules-extra-$(uname -r)"
fi
apt-get install -y doca-openvswitch-switch=3.5.0052-1 doca-openvswitch-common=3.5.0052-1
systemctl restart openvswitch-switch
