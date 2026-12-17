#!/usr/bin/env bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
set -euo pipefail
trap 'vm start cx9-ecpf-control || true' EXIT
vm stop cx9-ecpf-control
sleep 2
set +e
vm shell cx9-ecpf-host -- ping -n -I ens18np0 -c 3 -W 1 198.18.50.2 </dev/null
result=$?
set -e
[[ $result == 1 ]]
vm start cx9-ecpf-control
trap - EXIT
for attempt in {1..15}; do
 if vm shell cx9-ecpf-host -- ping -n -I ens18np0 -c 3 -W 1 198.18.50.2 </dev/null; then echo 'PASS: ECPF VM stop revoked grant; restart restored traffic'; exit 0; fi
 sleep 1
done
exit 1
