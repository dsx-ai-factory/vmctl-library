#!/bin/bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
set -euo pipefail
fixture=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
vm cp "$fixture/driver-control.sh" cx9-ecpf-control:/tmp/cx9-driver-control.sh
control() { vm shell cx9-ecpf-control -- sudo bash /tmp/cx9-driver-control.sh "$1" </dev/null; }
probe() { vm shell cx9-ecpf-host -- ping -n -I ens18np0 -c "$1" -W 1 198.18.50.2 </dev/null; }
probe 5
trap 'control bind || true' EXIT
control unbind
sleep 2
set +e
probe 3
result=$?
set -e
[[ $result == 1 ]] || { echo "Expected no replies, got exit $result"; exit 1; }
control bind
trap - EXIT
sleep 2
probe 5
printf 'PASS: stock ECPF driver unbind revoked host traffic; rebind restored it\n'
