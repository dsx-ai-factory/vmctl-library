#!/usr/bin/env bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
set -euo pipefail
fixture=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
: "${VM_CHECKPOINT_TEST_OUTPUT:?set a new private evidence directory}"
mkdir -m 0700 "$VM_CHECKPOINT_TEST_OUTPUT"
out=$(cd -- "$VM_CHECKPOINT_TEST_OUTPUT" && pwd)
cleanup() {
 result=$?
 trap - EXIT
 if ((result!=0));then
  for side in a b;do
   if ! vm shell "checkpoint-rdma-$side" -- sudo sh -c 'for p in /tmp/rdma-client.log /tmp/rdma-server.log;do if test -e "$p";then cat "$p";fi;done;ip -br address;ip neigh';then
    printf 'Unable to collect guest diagnostics for %s\n' "$side" >&2
   fi
  done
 fi
 vm stack down --force nico-checkpoint-rdma || result=1
 exit "$result"
}
trap cleanup EXIT
vm stack up -f "${VM_CHECKPOINT_TEST_STACK:-$fixture/stack.yaml}"
declare -A rdma netdev
for side in a b;do
 node=checkpoint-rdma-$side
 vm shell "$node" -- sudo env DEBIAN_FRONTEND=noninteractive bash -ceu 'apt-get update -qq; apt-get install -y perftest rdma-core ibverbs-utils'
 vm shell "$node" -- sudo modprobe mlx5_ib
 vm shell "$node" -- bash -ceu 'uname -a; dpkg-query -W perftest rdma-core libibverbs1 ibverbs-providers; ibv_devinfo' > "$out/$side-versions.txt"
 vm shell "$node" -- cat /proc/sys/kernel/random/boot_id > "$out/$side-boot-before.txt"
 vm shell "$node" -- sudo sh -ceu 'truncate -s 8388608 /dev/shm/rdma-buffer; printf 0xa5a5a5a5 > /tmp/rdma-destination-pattern; printf checkpoint-rdma-proof > /dev/shm/checkpoint-proof'
 ip=198.18.81.1;[[ $side == b ]] && ip=198.18.81.2
 mac=02:00:00:09:81:01;[[ $side == b ]] && mac=02:00:00:09:81:02
 net=$(vm shell "$node" -- python3 -c 'from pathlib import Path;import sys;links=[p.name for p in Path("/sys/class/net").iterdir() if (p/"address").read_text().strip()==sys.argv[1]];assert len(links)==1,links;print(links[0])' "$mac")
 netdev[$side]=$net
 rdma[$side]=$(vm shell "$node" -- python3 -c 'from pathlib import Path;import sys;devs=list((Path("/sys/class/net")/sys.argv[1]/"device/infiniband").iterdir());assert len(devs)==1,devs;print(devs[0].name)' "$net")
 vm shell "$node" -- sudo ip address replace "$ip/24" dev "$net"
 vm shell "$node" -- sudo ip link set "$net" mtu 4096 up
done
if [[ -n ${VM_CHECKPOINT_PCC_PROBE:-} ]];then
 vm cp "$VM_CHECKPOINT_PCC_PROBE" checkpoint-rdma-a:/tmp/pcc-probe.bin
 vm shell checkpoint-rdma-a -- sudo python3 -c 'import pathlib,socket,sys;packet=pathlib.Path("/tmp/pcc-probe.bin").read_bytes();s=socket.socket(socket.AF_PACKET,socket.SOCK_RAW,socket.htons(3));s.bind((sys.argv[1],0));assert s.send(packet)==len(packet);s.close()' "${netdev[a]}"
fi
start_traffic() {
vm shell checkpoint-rdma-b -- sudo sh -ceu 'nohup stdbuf -oL ib_write_bw -d "$1" -x 1 -s 4097 -t 8 -I 0 --run_infinitely --mmap=/dev/shm/rdma-buffer --payload_file_path=/tmp/rdma-destination-pattern > /tmp/rdma-server.log 2>&1 < /dev/null & echo $! > /tmp/rdma-test.pid' -- "${rdma[b]}"
vm shell checkpoint-rdma-b -- sudo python3 -c '
import pathlib,time
for _ in range(100):
 if any(line.split()[1].endswith(":4853") and line.split()[3]=="0A" for line in pathlib.Path("/proc/net/tcp").read_text().splitlines()[1:]):break
 time.sleep(.1)
else:raise SystemExit("perftest server did not listen: "+pathlib.Path("/tmp/rdma-server.log").read_text())
'
vm shell checkpoint-rdma-a -- sudo sh -ceu 'nohup stdbuf -oL ib_write_bw -d "$1" -x 1 -s 4097 -t 8 -I 0 --run_infinitely --mmap=/dev/shm/rdma-buffer 198.18.81.2 > /tmp/rdma-client.log 2>&1 < /dev/null & echo $! > /tmp/rdma-test.pid' -- "${rdma[a]}"
}
# Require successful payload movement before capture, rather than a started PID.
verify() {
 local phase=$1
 for side in a b;do
  vm shell "checkpoint-rdma-$side" -- sudo cat /dev/shm/rdma-buffer > "$out/$phase-$side.bin"
 done
 vm shell checkpoint-rdma-b -- sudo cat /tmp/rdma-server.log > "$out/$phase-server.log"
 vm shell checkpoint-rdma-a -- sudo cat /tmp/rdma-client.log > "$out/$phase-client.log"
 python3 "$fixture/../../../../connectx9/tests/rdma/verify-transfer.py" "$out/$phase-server.log" "$out/$phase-b.bin" 4097 "$out/$phase-a.bin"
}
# Keep waits short and require observable progress in the perftest reports.
progress() {
 local phase=$1
 vm shell checkpoint-rdma-a -- sudo python3 -c '
import pathlib,re,time
p=pathlib.Path("/tmp/rdma-client.log")
def reports():return len(re.findall(r"^\s*4097\s+\d+\s+",p.read_text(),re.M))
before=reports()
for _ in range(100):
 if reports()>before:break
 time.sleep(.1)
else:raise SystemExit("RDMA completions stopped: "+p.read_text())
'
 verify "$phase"
}
start_traffic
progress before
vm stack snapshot nico-checkpoint-rdma --output "$out/snapshot" --insecure
if [[ -n ${VM_CHECKPOINT_PCC_PROBE:-} ]];then python3 "$fixture/check-responder.py" "$out/snapshot";fi
for side in a b;do vm unpause "checkpoint-rdma-$side";done
progress source-resumed
vm stack down --force nico-checkpoint-rdma
vm stack restore "$out/snapshot"
for side in a b;do
 node=checkpoint-rdma-$side
 vm shell "$node" -- cat /proc/sys/kernel/random/boot_id > "$out/$side-boot-after.txt"
 cmp "$out/$side-boot-before.txt" "$out/$side-boot-after.txt"
 vm shell "$node" -- sh -ceu 'test "$(cat /dev/shm/checkpoint-proof)" = checkpoint-rdma-proof'
done
# Native snapshots preserve device configuration, not active RDMA continuity.
# Preserve the old application logs, then close its QPs and create fresh ones.
for side in a b;do
 node=checkpoint-rdma-$side
 vm shell "$node" -- sudo sh -ceu 'for role in client server;do p=/tmp/rdma-$role.log;if test -f "$p";then cat "$p";fi;done' > "$out/restored-old-$side.log"
 vm shell "$node" -- sudo python3 -c '
import os,pathlib,signal,time
pid=int(pathlib.Path("/tmp/rdma-test.pid").read_text())
proc=pathlib.Path("/proc")/str(pid)
def active():
 try:
  state=(proc/"stat").read_text().rsplit(")",1)[1].split()[0]
  if state=="Z":return False
  if (proc/"comm").read_text().strip()!="ib_write_bw":
   raise SystemExit("perftest PID belongs to another process")
  return True
 except FileNotFoundError:return False
if active():
 try:os.kill(pid,signal.SIGTERM)
 except ProcessLookupError:pass
for _ in range(100):
 if not active():break
 time.sleep(.1)
else:raise SystemExit("restored perftest did not stop")
'
 # Clearing both buffers prevents pre-snapshot bytes from proving a new write.
 vm shell "$node" -- sudo sh -ceu 'truncate -s 0 /dev/shm/rdma-buffer; truncate -s 8388608 /dev/shm/rdma-buffer'
done
start_traffic
progress reconnected
printf 'PASS: source RDMA resumes and fresh connections transfer after KVM restore; boot IDs and RAM retained\n'
