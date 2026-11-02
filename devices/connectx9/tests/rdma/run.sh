#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
set -euo pipefail
fixture=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
cd "$fixture"
evidence=$(realpath -m "${1:?provide an evidence directory outside the source tree}")
mkdir -p "$evidence"
cleanup() {
 local result=$?
 trap - EXIT
 vm stack down -f vm.yaml || result=1
 exit "$result"
}
trap cleanup EXIT
python3 "$fixture/../../../../scripts/stage-connectx9.py"
vm stack up -f vm.yaml
declare -A rdma
for node in connectx9-a connectx9-b; do
 vm shell "$node" -- sudo env DEBIAN_FRONTEND=noninteractive bash -c 'apt-get update && apt-get install -y perftest rdma-core ibverbs-utils'
 vm shell "$node" -- bash -c 'uname -a; ib_write_bw --version; dpkg-query -W perftest rdma-core libibverbs1 ibverbs-providers; ibv_devinfo' > "$evidence/$node-versions.txt"
 rdma[$node]=$(vm shell "$node" -- bash -c 'set -- /sys/class/infiniband/*; [[ $# == 1 && -e $1 ]] || exit 1; basename "$1"')
done

vm shell connectx9-a -- sudo bash -c 'ip address replace 198.18.9.1/24 dev enp9s0np0; ip link set enp9s0np0 mtu 4096 up'
vm shell connectx9-b -- sudo bash -c 'ip address replace 198.18.9.2/24 dev enp9s0np0; ip link set enp9s0np0 mtu 4096 up'
for size in 256 4097 65536; do
 for direction in forward reverse; do
  source=connectx9-a;destination=connectx9-b;ip=198.18.9.2
  if [[ $direction == reverse ]];then source=connectx9-b;destination=connectx9-a;ip=198.18.9.1;fi
  for node in "$source" "$destination";do vm shell "$node" -- sudo bash -c 'truncate -s 8388608 /tmp/mock-gpu.bin; python3 -c '"'"'from pathlib import Path; Path("/tmp/source-pattern.txt").write_text(",".join("0x%08x" % ((i*2654435761+0x11223344)&0xffffffff) for i in range(16384)))'"'"'; printf "0xa5a5a5a5" > /tmp/destination-pattern.txt';done
  vm shell "$destination" -- sudo timeout 40 stdbuf -oL ib_write_bw -d "${rdma[$destination]}" -x 1 -s "$size" -n 5 -t 1 -I 0 --mmap=/tmp/mock-gpu.bin --payload_file_path=/tmp/destination-pattern.txt > "$evidence/${direction}-${size}-server.log" 2>&1 & server=$!
  sleep 1
  vm shell "$source" -- sudo timeout 35 stdbuf -oL ib_write_bw -d "${rdma[$source]}" -x 1 -s "$size" -n 5 -t 1 -I 0 --mmap=/tmp/mock-gpu.bin --payload_file_path=/tmp/source-pattern.txt "$ip" > "$evidence/${direction}-${size}-client.log" 2>&1
  wait "$server"
  vm shell "$destination" -- sudo cat /tmp/mock-gpu.bin > "$evidence/${direction}-${size}-received.bin"
  vm shell "$source" -- sudo cat /tmp/mock-gpu.bin > "$evidence/${direction}-${size}-source.bin"
  python3 "$fixture/verify-transfer.py" "$evidence/${direction}-${size}-server.log" "$evidence/${direction}-${size}-received.bin" "$size" "$evidence/${direction}-${size}-source.bin"
 done
done

printf "CONNECTX9_RDMA_WRITE_VERIFIED\n"
