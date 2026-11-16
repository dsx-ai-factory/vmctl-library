#!/bin/bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT

set -euo pipefail
fixture=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
out=${1:?provide evidence directory}
mkdir -p "$out"
ctl() { vm shell cx9-planeprobe-control -- /tmp/doca-xplane-client maintenance "$@" </dev/null; }
run() {
 local node=$1; shift
 if [[ $node == peer ]]; then vm shell cx9-planeprobe-peer -- sudo ip netns exec "plane$plane" "$@" </dev/null
 else vm shell cx9-planeprobe-host -- sudo "$@" </dev/null; fi
}
for plane in 0 1; do
 ctl set-link-maintenance --pf_name ens18np0 --enabled $([[ $plane == 0 ]] && echo false || echo true)
 ctl set-link-maintenance --pf_name ens19np1 --enabled $([[ $plane == 1 ]] && echo false || echo true)
 vm shell cx9-planeprobe-host -- sudo ip neigh flush dev ens18np0
 sleep 2
 for size in 256 4097 65536; do
  for direction in forward reverse; do
   source=host; destination=peer; ip=198.18.50.2; srcdev=rocep1s0; dstdev=rocep$((plane+1))s0
   if [[ $direction == reverse ]]; then source=peer; destination=host; ip=198.18.50.1; srcdev=rocep$((plane+1))s0; dstdev=rocep1s0; fi
   tag=plane$plane-$direction-$size
   for node in host peer; do run "$node" bash /tmp/cx9-buffers.sh; done
   run "$destination" timeout 60 stdbuf -oL ib_write_bw -d "$dstdev" -x 1 -s "$size" -n 64 -t 8 -I 0 --mmap=/dev/shm/mock-gpu.bin --payload_file_path=/tmp/destination-pattern.txt > "$out/$tag-server.log" 2>&1 &
   server=$!
   sleep 1
   run "$source" timeout 55 stdbuf -oL ib_write_bw -d "$srcdev" -x 1 -s "$size" -n 64 -t 8 -I 0 --mmap=/dev/shm/mock-gpu.bin "$ip" > "$out/$tag-client.log" 2>&1
   wait "$server"
   run "$destination" cat /dev/shm/mock-gpu.bin > "$out/$tag-received.bin"
   run "$source" cat /dev/shm/mock-gpu.bin > "$out/$tag-source.bin"
   python3 "$fixture/../rdma/verify-transfer.py" "$out/$tag-server.log" "$out/$tag-received.bin" "$size" "$out/$tag-source.bin"
  done
 done
done
echo 'PASS: 768 RDMA WRITEs, twelve destination-buffer comparisons, both Xplane-selected planes'
