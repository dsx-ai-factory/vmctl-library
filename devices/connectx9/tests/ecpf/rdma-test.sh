#!/bin/bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
set -euo pipefail
fixture=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
out=${1:?provide an evidence directory}
mkdir -p "$out"
prefix=${CX9_TEST_PREFIX:-cx9-ecpf}
declare -A rdma
for node in "$prefix-host" "$prefix-peer"; do
 rdma[$node]=$(vm shell "$node" -- bash -c 'set -- /sys/class/infiniband/*; [[ $# == 1 && -e $1 ]] || exit 1; basename "$1"' </dev/null)
done
for size in 256 4097 65536; do
 for direction in forward reverse; do
  source=$prefix-host; destination=$prefix-peer; ip=198.18.50.2
  if [[ $direction == reverse ]]; then source=$prefix-peer; destination=$prefix-host; ip=198.18.50.1; fi
  for node in "$source" "$destination"; do
   vm shell "$node" -- sudo bash /tmp/cx9-buffers.sh </dev/null
  done
  vm shell "$destination" -- sudo timeout 180 stdbuf -oL ib_write_bw -d "${rdma[$destination]}" -x 1 -s "$size" -n 64 -t 8 -I 0 --mmap=/dev/shm/mock-gpu.bin --payload_file_path=/tmp/destination-pattern.txt </dev/null > "$out/$direction-$size-server.log" 2>&1 &
  server=$!
  sleep 1
  vm shell "$source" -- sudo timeout 175 stdbuf -oL ib_write_bw -d "${rdma[$source]}" -x 1 -s "$size" -n 64 -t 8 -I 0 --mmap=/dev/shm/mock-gpu.bin "$ip" </dev/null > "$out/$direction-$size-client.log" 2>&1
  wait "$server"
  vm shell "$destination" -- sudo cat /dev/shm/mock-gpu.bin </dev/null > "$out/$direction-$size-received.bin"
  vm shell "$source" -- sudo cat /dev/shm/mock-gpu.bin </dev/null > "$out/$direction-$size-source.bin"
  python3 "$fixture/../rdma/verify-transfer.py" "$out/$direction-$size-server.log" "$out/$direction-$size-received.bin" "$size" "$out/$direction-$size-source.bin"
 done
done
echo 'PASS: 384 stock RDMA WRITEs through managed host PF; destination bytes verified'
