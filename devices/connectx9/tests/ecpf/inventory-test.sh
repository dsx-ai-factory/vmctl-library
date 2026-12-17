#!/bin/bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
set -euo pipefail
fixture=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
vm cp "$fixture/query-inventory.c" cx9-ecpf-control:/tmp/query-inventory.c
vm shell cx9-ecpf-control -- cc -Wall -Wextra -Werror /tmp/query-inventory.c -o /tmp/query-inventory -lmlx5 -libverbs </dev/null
vm cp cx9-ecpf-control:/tmp/query-inventory "$work/query-inventory"
vm cp "$work/query-inventory" cx9-ecpf-host:/tmp/query-inventory
for pair in cx9-ecpf-control:enabled cx9-ecpf-host:denied; do
 node=${pair%:*}; expected=${pair#*:}
 rdma=$(vm shell "$node" -- ls /sys/class/infiniband </dev/null)
 [[ $rdma =~ ^[a-zA-Z0-9_]+$ ]]
 vm shell "$node" -- chmod +x /tmp/query-inventory </dev/null
 vm shell "$node" -- sudo /tmp/query-inventory "$rdma" "$expected" </dev/null
done
echo 'PASS: stock DEVX query reports ECPF host PF enabled with zero VFs; host role denied'
