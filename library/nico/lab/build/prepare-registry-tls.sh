#!/bin/sh
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
set -eu
host=${1:?registry host required}
state_dir=${2:?certificate directory required}
san=$(python3 - "$host" <<'PY'
import ipaddress
import re
import sys

host = sys.argv[1]
try:
    print("IP:" + str(ipaddress.IPv4Address(host)))
except ValueError:
    label = r"[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?"
    if (len(host) > 253 or re.fullmatch(r"[0-9.]+", host)
            or not all(re.fullmatch(label, part) for part in host.split("."))):
        sys.exit("Invalid DPF registry hostname")
    print("DNS:" + host)
PY
)
umask 077
openssl req -x509 -newkey rsa:2048 -nodes -days 30 \
  -subj /CN=registry -addext "subjectAltName=$san" \
  -keyout "$state_dir/registry.key" -out "$state_dir/registry.crt"
chmod 0644 "$state_dir/registry.crt"
